#!/usr/bin/perl
# search-path-audit.pl <extension-dir>
#
# PostgreSQL runs an extension's script with a search_path of the extension's
# own schema and its requirements', pg_catalog ahead of them, and restores the
# session's afterwards. A script that replaces that path with one the database
# owner can set would look names up in the owner's schemas, and some of these
# scripts run as the bootstrap superuser (ADR092 D3). So the build fails when a
# script the image carries, or a function it both makes and runs,
#   - sets or resets search_path for longer than the script (no LOCAL);
#   - builds such a SET statement as text; or
#   - reads a search_path from the server's settings or a database's.
#
# One function may do the last: PostGIS's AddToSearchPath, whose job is to add a
# schema to the database's own search_path. It leaves that path in effect, so
# after a script calls it only statements that look nothing up there may follow.
use strict;
use warnings;

my $dir = shift or die "usage: search-path-audit.pl <extension-dir>\n";
my $helper = qr/\w*AddToSearchPath/i;
# Every name in these is schema-qualified, and none evaluates an expression.
my $inert = qr/^(?:
    GRANT\ [A-Z, ]+\ ON\ (?:SCHEMA\ \w+|ALL\ \w+\ IN\ SCHEMA\ \w+|(?:TABLE\ )?\w+\.\w+)\ TO\ \w+
  | SELECT\ pg_catalog\.pg_extension_config_dump\(\s*'\w+\.\w+',\s*'[^']*'\s*\)
  | DROP\ FUNCTION\ \w+\.\w+\(pg_catalog\.\w+\)
  )$/xi;

# A script's statements, without comments and with each run of white space made
# one space. Strings and dollar-quoted bodies are kept, so a semicolon in one
# ends nothing.
sub statements {
  my $sql = shift;
  my ($one, @all) = ('');
  while ($sql =~ /\G(?:(--[^\n]*|\/\*.*?\*\/)|('(?:[^']|'')*')|((\$\w*\$).*?\4)|(;)|([^;'\$\/-]+|.))/gcs) {
    if (defined $1) { $one .= ' ' }
    elsif (defined $3) { (my $body = $3) =~ s/--[^\n]*//g; $one .= $body }
    elsif (defined $5) { push @all, $one; $one = '' }
    else { $one .= $2 // $6 }
  }
  return grep { length } map { s/\s+/ /g; s/^ | $//g; $_ } @all, $one;
}

# What the script runs: its statements, and the body of every function of its
# own that one of them calls, directly or through another. Naming a function in a
# string, or in an ALTER or DROP FUNCTION, does not call it.
sub executed {
  my (%function, @run, %seen);
  for my $statement (@_) {
    if ($statement =~ /^CREATE (?:OR REPLACE )?(?:FUNCTION|PROCEDURE) ([\w.@":]+) ?\(/i) {
      (my $name = lc $1) =~ s/.*\.|"//g;
      push @{$function{$name}}, $statement;
    }
    else { push @run, $statement }
  }
  for (my $i = 0; $i < @run; $i++) {
    (my $code = $run[$i]) =~ s/'(?:[^']|'')*'|\bFUNCTION [\w.]+ ?\(/''/gi;
    for my $name (map { lc } $code =~ /(\w+)"? ?\(/g) {
      push @run, @{$function{$name}} if $function{$name} && !$seen{$name}++;
    }
  }
  return @run;
}

my $scripts = 0;
my @bad;
# PostgreSQL runs only scripts with a version in their name.
for my $path (sort glob("$dir/*--*.sql")) {
  next if -l $path;
  open my $fh, '<', $path or die "$path: $!\n";
  my $sql = do { local $/; <$fh> };
  close $fh;
  $scripts++;
  next unless $sql =~ /search_?path/i;
  (my $script = $path) =~ s{.*/}{};
  my $report = sub { push @bad, "$script: $_[0]: " . substr($_[1], 0, 120) };
  my @statements = statements($sql);
  for my $statement (executed(@statements)) {
    if ($statement =~ /^SET (?!LOCAL\b)(?:SESSION )?search_path\b|^RESET (?:search_path|ALL)\b|^DISCARD\b/i
        || $statement =~ /^SELECT (?:pg_catalog\.)?set_config\( ?'search_path'.*\bfalse ?\)$/i) {
      $report->('sets search_path for longer than the script', $statement);
    }
    elsif ($statement =~ /\bEXECUTE ?(?:\w+(?:\.\w+)? ?\( ?)?E?' ?SET (?:SESSION )?search_path/i) {
      $report->('builds a SET search_path statement as text', $statement);
    }
    elsif ($statement =~ /'\^?search_path/i
           && $statement =~ /\b(?:reset_val|boot_val|pg_settings|pg_file_settings|pg_db_role_setting)\b/i
           && $statement !~ /^CREATE (?:OR REPLACE )?FUNCTION (?:\w+\.)?$helper ?\(/i) {
      $report->('reads a search_path from a setting', $statement);
    }
  }
  my $called = 0;
  for my $statement (@statements) {
    $report->('follows AddToSearchPath', $statement) if $called && $statement !~ $inert;
    $called ||= $statement =~ /^SELECT (?:\w+\.)?$helper ?\(/i;
  }
}
$scripts or die "search-path-audit: no scripts in $dir\n";
die join("\n", 'search-path-audit: a script does not keep to its own search_path:', @bad), "\n" if @bad;
print "search-path-audit: $scripts scripts keep to their own search_path\n";
