#!/usr/bin/perl
# postgis-qualify.pl <pin> <major> <extension-dir>          (enforce, the build)
# postgis-qualify.pl --derive <pin-ignored> <major> <dir>   (emit pin lines)
#
# Some of the PostGIS family's install and update scripts run as the bootstrap
# superuser (ADR092 D3) and reach a pg_catalog operator or function through an
# unqualified name, against operands of the catalog's own types (oid, the reg*
# types, name, "char", the character types, integers). A database owner may
# define, in a schema on the script's search_path, an operator or function of
# that name whose operand types match more closely than the catalog's, and the
# script would run the owner's. This rewrites those references to name
# pg_catalog explicitly, so the script runs the catalog's and nobody else's.
# check.sh's owner_lures gate proves, on the built image, that none is left;
# this is what makes that gate pass. The rewrite touches code only, never a
# string literal or comment: a literal is data (shell text the loader emits,
# dynamic SQL a function runs later as the caller, the spatial_ref_sys rows)
# that a blind rewrite would corrupt, while a function body the script itself
# calls is ordinary code and is qualified like the rest.
#
# The rewrite is derived against exact PostGIS package versions and exact
# script bytes, both pinned in postgis-qualify.pin. A changed version or script
# fails the build here: re-derive the pin (--derive; see README "Qualifying the
# PostGIS scripts"), which re-runs this same rewrite, then re-run the gate.
# Nothing lets a PostGIS upgrade reach production without that check.
use strict;
use warnings;
use Digest::SHA qw(sha256_hex);

my $mode = '';
if (@ARGV && $ARGV[0] =~ /^--(derive|qualify-stdin)$/) { $mode = $1; shift @ARGV; }
my ($pinfile, $major, $dir);

my $recheck = "re-derive the pin (postgis-qualify.pl --derive; deploy/pg-operand/"
  . "README.md, \"Qualifying the PostGIS scripts\") and re-run the gate";
sub fail { die "postgis-qualify: $_[0]\n  $recheck\n" }

# ---- the qualification pass -------------------------------------------------
my $namecol = qr/\b(?:[a-z_][a-z_0-9]*\.)?(?:oprname|proname|typname|relname|nspname|attname|amname|opcname|opfname|conname|enumlabel|spcname|collname|rolname|datname|indexname|tablename|schemaname|table_name|table_schema|column_name|constraint_name|f_table_name|f_table_schema|f_geometry_column|f_table_catalog|r_table_name|r_table_schema|r_raster_column|o_table_name|o_table_schema|o_raster_column)\b/;
my $oidcol = qr/\b(?:[a-z_][a-z_0-9]*\.)?(?:oid|refobjid|objid|refclassid|classid|oprcode|oprrest|oprjoin|oprleft|oprright|oprresult|oprnegate|oprcom|amproc|amproclefttype|amprocrighttype|castfunc|castsource|casttarget|atttypid|attrelid|indexrelid|indrelid|conrelid|contypid|connamespace|relnamespace|typnamespace|pronamespace|oprnamespace|extnamespace|typrelid|typelem|typarray|prorettype|opcintype|opckeytype|opcmethod|opfmethod|enumtypid|conindid|confrelid|extconfig)\b/;
my $charcol = qr/\b(?:[a-z_][a-z_0-9]*\.)?(?:relkind|relpersistence|relreplident|typtype|typcategory|typalign|typstorage|prokind|provolatile|proparallel|contype|confmatchtype|confupdtype|confdeltype|castcontext|castmethod|collprovider|amtype|datlocprovider)\b/;
my $regcast = qr/::\s*(?:pg_catalog\.)?(?:regclass|regproc|regprocedure|regtype|regoper|regoperator|regnamespace|regrole|regconfig|regdictionary|regcollation|oid)\b/;
my $strcast = qr/::\s*(?:pg_catalog\.)?(?:"char"|char|bpchar|character(?:\s+varying)?|text|varchar|name)\b/;
my $cmp = qr/(?<![:<>!~|\@&*+\/%=-])(?:<=|>=|<>|!=|=|<|>|~~\*?|!~~\*?|~\*?|!~\*?)(?![<>=~!|\@&*+\/%-])/;
my @funcs = qw(lower upper btrim ltrim rtrim length quote_ident quote_literal
               quote_nullable array_upper array_lower array_length
               array_to_string array_append array_remove array_cat string_to_array);

sub qop { "OPERATOR(pg_catalog.$_[0])" }

sub qualify_region {
  my $t = shift;
  my $n = 0;
  # An operator after a catalog-typed column, or after a cast to a catalog
  # type, is the catalog's: name it so.
  for my $lhs ($namecol, $oidcol, $charcol, $regcast, $strcast) {
    $$t =~ s{($lhs\s*)($cmp)(?=\s)}{ $n++; $1 . qop($2) }ge;
  }
  # An operator before such a cast on its right operand, likewise.
  $$t =~ s{($cmp)(\s*(?:'[^']*'|\$?\d+|[a-z_][a-z_0-9.]*)\s*(?:$regcast|$strcast))}{ $n++; qop($1) . $2 }ge;
  for my $f (@funcs) {
    $$t =~ s{(?<![A-Za-z0-9_.\@])\Q$f\E(\s*\()}{ $n++; "pg_catalog.$f$1" }ge;
  }
  # A membership test picks = by type resolution, which an owner can win; there
  # is no operator token to qualify, so it becomes an explicit ALL/ANY with
  # pg_catalog's. The subquery form is all in one code run; the literal-list
  # form spans the string tokens and is done in qualify() instead.
  $$t =~ s{\b(NOT\s+)?IN\s*\(\s*(SELECT\b)}{ $n++; $1 ? qop('<>') . " ALL ($2" : qop('=') . " ANY ($2" }gei;
  return $n;
}

# Qualify the script's code, never its string literals or comments. A string
# literal is data (shell text the loader emits, dynamic SQL a function runs
# later as the caller, the spatial_ref_sys rows) and a rewrite there would
# corrupt it or reach code that never runs as the superuser; a function body
# that the script itself calls is ordinary code and is qualified. split keeps
# the delimiters, so the odd elements are the strings and comments, left as is.
sub qualify {
  my $sref = shift;
  my $n = 0;
  my @toks = split m{('(?:[^']|'')*'|--[^\n]*|/\*(?:[^*]|\*(?!/))*\*/)}s, $$sref, -1;
  for my $i (0 .. $#toks) {
    next if $i % 2;
    $n += qualify_region(\$toks[$i]);
  }
  $n += qualify_in_list(\@toks);
  $$sref = join('', @toks);
  $n += harden($sref);
  return $n;
}

# ---- harden: the search_path and schema-resolution rewrites -----------------
# A few of these scripts, run as the bootstrap superuser (ADR092 D3), take a
# search_path from the reset value or the stored database setting, or find
# PostGIS's schema by the name of one of its objects. All of that is text the
# database owner controls. These rewrites leave the scripts on the search_path
# PostgreSQL gives an extension script (its own schema, then its requirements',
# with pg_catalog ahead of both), name every schema as the catalog's own
# pg_extension record does, and give a call's literals the types of the function
# it means. They run after the qualification pass, so they match its output, and
# a second pass changes nothing.
#
# An honest install keeps its results. The tiger geocoder's leaves the session's
# search_path as it was; AddToSearchPath still adds topology, and 3.6.4's tiger,
# to the database's search_path and the session's, as the last thing its script
# does (search-path-audit.pl holds every script to that order). PG16+ PostGIS
# carries the schema and type changes upstream (@extschema:name@, typmods), so
# those rewrites find nothing to do there. check.sh's owner_shadows and
# owner_search_path gates prove, on the built image, that none of these steps
# runs owner code.
sub harden {
  my $t = shift;
  my $n = 0;

  # tiger's per-install search_path: the schema it is given, then PostGIS's and
  # fuzzystrmatch's, until the script or the caller's transaction ends. It does
  # not name pg_catalog, so PostgreSQL searches that first, and never the schemas
  # a database setting names.
  $n += ($$t =~ s{^\tSELECT reset_val INTO var_cur_search_path FROM pg_catalog\.pg_settings WHERE name = 'search_path';\n\n\tEXECUTE 'SET search_path = ' \|\| pg_catalog\.quote_ident\(a_schema_name\) \|\| ', ' \|\| var_cur_search_path;}
                 {\tSELECT pg_catalog.concat_ws(', ', pg_catalog.quote_ident(a_schema_name),
			pg_catalog.string_agg(DISTINCT pg_catalog.quote_ident(n.nspname), ', '), 'pg_temp')
		INTO var_cur_search_path
		FROM pg_catalog.pg_extension e, pg_catalog.pg_namespace n
		WHERE e.extname OPERATOR(pg_catalog.=) ANY (ARRAY['postgis', 'fuzzystrmatch'])
		AND e.extnamespace OPERATOR(pg_catalog.=) n.oid
		AND n.nspname OPERATOR(pg_catalog.<>) 'pg_catalog';

	PERFORM pg_catalog.set_config('search_path', var_cur_search_path, true);}mg);

  # tiger 3.6.4 (PG13-15) calls AddToSearchPath, which puts the database's own
  # search_path in effect, before its last statements. Call it after them, by
  # its schema, and drop it there.
  if ($$t =~ s{^SELECT postgis_extension_AddToSearchPath\('tiger'\);\n}{}m) {
    $$t =~ s{^DROP FUNCTION IF EXISTS postgis_extension_AddToSearchPath\((?:varchar|text)\);\n}{}mg;
    $$t .= "\nSELECT tiger.postgis_extension_AddToSearchPath('tiger'::pg_catalog.text);\n"
      . "DROP FUNCTION tiger.postgis_extension_AddToSearchPath(pg_catalog.text);\n";
    $n++;
  }

  # topology 3.6.4 (PG13-15) passes these two helpers bare literals, which
  # PostgreSQL would match to a text overload before the helper's own types.
  $n += ($$t =~ s{^(SELECT topology\.AddToSearchPath\('topology')\);}{$1::pg_catalog.varchar);}mg);
  $n += ($$t =~ s{^(SELECT _postgis_add_column_to_table\('[^']*')(,\s*'[^']*')(,\s*'[^']*')(, (?:true|false), '[^']*')(,\s*'[^']*')\);}
                 {$1::pg_catalog.regclass$2::pg_catalog.name$3::pg_catalog.text$4::pg_catalog.text$5::pg_catalog.text);}mg);

  # the family's AddToSearchPath helpers' session search_path: set the value, do
  # not parse it.
  $n += ($$t =~ s{\bEXECUTE 'SET search_path = ' \|\| ([^;]+);}
                 {PERFORM pg_catalog.set_config('search_path', $1, false);}g);

  # the AddToSearchPath helpers' database-level search_path: set the session
  # value, then persist it with ALTER DATABASE ... FROM CURRENT, which copies
  # the current value without parsing it. That one statement, written before,
  # is all the helper runs with the value in effect until its own last one.
  $n += ($$t =~ s{^(\s*)EXECUTE 'ALTER DATABASE '\s*\|\|\s*(.+?)\s*\|\|\s*' SET search_path = '\s*\|\|\s*var_cur_search_path\s*;}
                 {${1}var_result := 'ALTER DATABASE ' || $2 || ' SET search_path FROM CURRENT';
${1}PERFORM pg_catalog.set_config('search_path', var_cur_search_path, false);
${1}EXECUTE var_result;
${1}PERFORM pg_catalog.set_config('search_path', 'pg_catalog, pg_temp', false);}gsm);

  # PostGIS Raster must share PostGIS's schema; read that schema from the
  # extension record, not from whichever object is named postgis_lib_version
  # first, and name the comparison operator.
  $n += ($$t =~ s{INTO nsp FROM pg_catalog\.pg_proc p, pg_catalog\.pg_namespace n\n(\s*)WHERE p\.proname OPERATOR\(pg_catalog\.=\) 'postgis_lib_version'\n(\s*)AND p\.pronamespace OPERATOR\(pg_catalog\.=\) n\.oid;}
                 {INTO nsp FROM pg_catalog.pg_extension e, pg_catalog.pg_namespace n\n${1}WHERE e.extname OPERATOR(pg_catalog.=) 'postgis'\n${2}AND e.extnamespace OPERATOR(pg_catalog.=) n.oid;}g);
  $n += ($$t =~ s{\bIF nsp != pg_catalog\.current_schema\(\) THEN}
                 {IF nsp OPERATOR(pg_catalog.<>) pg_catalog.current_schema() THEN}g);

  # tiger 3.6.4 (PG13-15) names soundex and the census geometry predicates
  # unqualified; resolve fuzzystrmatch's and PostGIS's schemas from the
  # extension record and name them, through format(%I).
  for my $idx (['place_lookup_name_idx', 'place_lookup', ''],
               ['county_lookup_name_idx', 'county_lookup', ''],
               ['countysub_lookup_name_idx', 'countysub_lookup', ''],
               ['idx_tiger_featnames_snd_name', 'featnames', ' USING btree']) {
    my ($iname, $tbl, $using) = @$idx;
    $n += ($$t =~ s{^CREATE INDEX \Q$iname\E ON \Q$tbl$using\E \(  soundex\(name\) \);$}
      {DO \$bexidx\$ BEGIN\nEXECUTE pg_catalog.format('CREATE INDEX $iname ON $tbl$using ( %I.soundex(name) )', (SELECT n.nspname FROM pg_catalog.pg_extension e, pg_catalog.pg_namespace n WHERE e.extname OPERATOR(pg_catalog.=) 'fuzzystrmatch' AND e.extnamespace OPERATOR(pg_catalog.=) n.oid));\nEND \$bexidx\$;}mg);
  }
  if ($$t =~ /FUNCTION create_census_base_tables\(\)/) {
    $n += ($$t =~ s{(FUNCTION create_census_base_tables\(\)\n\tRETURNS text AS\n\$\$\nDECLARE var_temp text;)\nBEGIN\nvar_temp := tiger\.SetSearchPathForInstall\('tiger'\);}
      {$1 var_pgis text;\nBEGIN\nvar_temp := tiger.SetSearchPathForInstall('tiger');\nvar_pgis := (SELECT n.nspname FROM pg_catalog.pg_extension e, pg_catalog.pg_namespace n WHERE e.extname OPERATOR(pg_catalog.=) 'postgis' AND e.extnamespace OPERATOR(pg_catalog.=) n.oid);}g);
    $n += ($$t =~ s{(CREATE TABLE (?:IF NOT EXISTS )?tiger\.\w+\b.*?CONSTRAINT enforce_srid_geom CHECK \(st_srid\(the_geom\) = 4269\)\s*\));}
      { my $b = $1;
        $b =~ s/\bst_ndims\(the_geom\)/%1\$I.st_ndims(the_geom)/g;
        $b =~ s/\bgeometrytype\(the_geom\)/%1\$I.geometrytype(the_geom)/g;
        $b =~ s/\bst_srid\(the_geom\)/%1\$I.st_srid(the_geom)/g;
        "EXECUTE pg_catalog.format(\$bexddl\$$b\$bexddl\$, var_pgis);" }gse);
  }

  return $n;
}

# The literal-list membership form, <expr> [NOT] IN ('a','b'), has its items in
# the odd (string) tokens, so it is matched across tokens here, never inside a
# string: a code token that ends in "IN (" followed only by string items and
# comma separators and then a closing ")" becomes = ANY (ARRAY[...]) / <> ALL.
sub qualify_in_list {
  my $toks = shift;
  my $n = 0;
  for (my $k = 0; $k <= $#$toks; $k += 2) {
    $toks->[$k] =~ /(?:\b(NOT)\s+)?\bIN\s*\(\s*\z/i or next;
    my $not = defined $1;
    my $j = $k + 1;
    my $last;
    while ($j < $#$toks
           && $toks->[$j] =~ /\A'(?:[^']|'')*'\z/         # a string item
           && $toks->[$j + 1] =~ /\A\s*([,)])/) {         # separator or close
      if ($1 eq ')') { $last = $j; last }
      $toks->[$j + 1] =~ /\A\s*,\s*\z/ or last;           # only a comma between
      $j += 2;
    }
    defined $last or next;
    my ($op, $q) = $not ? ('<>', 'ALL') : ('=', 'ANY');
    $toks->[$k] =~ s/(?:\bNOT\s+)?\bIN\s*\(\s*\z/ qop($op) . " $q (ARRAY["/ei;
    $toks->[$last + 1] =~ s/\A(\s*)\)/$1]\)/;
    $n++;
  }
  return $n;
}

sub slurp { local $/; open my $fh, '<', $_[0] or fail("$_[0]: $!"); my $s = <$fh>; close $fh; $s }

sub postgis_packages {
  my @out;
  for my $row (split /\n/,
      `dpkg-query -W -f='\${Package}\t\${Version}\t\${db:Status-Status}\n' 'postgresql-$major-postgis*' 2>/dev/null`) {
    my ($name, $ver, $status) = split /\t/, $row;
    push @out, [$name, $ver] if defined $status && $status eq 'installed';
  }
  return sort { $a->[0] cmp $b->[0] } @out;
}

# ---- qualify-stdin: rewrite stdin to stdout (a test and inspection hook) ----
if ($mode eq 'qualify-stdin') {
  local $/;
  my $s = <STDIN>;
  qualify(\$s);
  print $s;
  exit 0;
}

($pinfile, $major, $dir) = @ARGV;
@ARGV == 3 or die "usage: postgis-qualify.pl [--derive] <pin> <major> <extension-dir>\n";

# ---- derive: emit the pin for this major ------------------------------------
if ($mode eq 'derive') {
  print "$major package $_->[0] $_->[1]\n" for postgis_packages();
  for my $path (sort glob("$dir/postgis*.sql")) {
    next if -l $path;
    my $s = slurp($path);
    my $copy = $s;
    next unless qualify(\$copy);
    (my $base = $path) =~ s{.*/}{};
    print "$major sha256 " . sha256_hex($s) . " $base\n";
  }
  exit 0;
}

# ---- enforce: read the pins for this major ----------------------------------
my (%pkg, %sha, @order);
for my $line (split /\n/, slurp($pinfile)) {
  $line =~ s/#.*//;
  next if $line =~ /^\s*$/;
  my @f = split ' ', $line;
  next unless $f[0] eq $major;
  if ($f[1] eq 'package') { $pkg{$f[2]} = $f[3] }
  elsif ($f[1] eq 'sha256') { $sha{$f[3]} = $f[2]; push @order, $f[3] }
  else { fail("bad pin line: $line") }
}
%pkg or fail("no package pins for PostgreSQL $major");
@order or fail("no script pins for PostgreSQL $major");

# Every installed postgis package is pinned, at the pinned version.
my %seen;
for my $p (postgis_packages()) {
  my ($name, $ver) = @$p;
  $seen{$name} = 1;
  exists $pkg{$name} or fail("installed package $name is not pinned");
  $pkg{$name} eq $ver or fail("package $name is $ver, pinned $pkg{$name}");
}
$seen{$_} or fail("pinned package $_ is not installed") for sort keys %pkg;

# Freeze, rewrite and re-check each pinned script.
my $changed = 0;
for my $file (@order) {
  my $path = "$dir/$file";
  -e $path && !-l $path or fail("pinned script $file is missing");
  my $s = slurp($path);
  sha256_hex($s) eq $sha{$file} or fail("script $file changed (sha256)");
  $changed += qualify(\$s);
  # Idempotence is the "no owner name is left" check: a second pass over the
  # rewritten text changes nothing once every reachable reference names
  # pg_catalog.
  my $residual = qualify(\$s);
  $residual == 0 or fail("script $file still has $residual unqualified reference(s) after the rewrite");
  # The search_path and schema-resolution forms are gone for good: none of the
  # dynamic-SET or name-resolved-schema shapes this hardens may remain.
  for my $bad (
      [qr/EXECUTE '(?:SET|set) search_path = '/,                "a dynamic SET of search_path"],
      [qr/\breset_val\b/,                                       "a search_path taken from the reset value"],
      [qr/AddToSearchPath\('\w+'\)/,                           "a helper called with a bare literal"],
      [qr/_postgis_add_column_to_table\('[^']*',/,             "a helper called with a bare literal"],
      [qr/' SET search_path = ' \|\| var_cur_search_path/,      "a dynamic database SET of search_path"],
      [qr/INTO nsp FROM pg_catalog\.pg_proc\b/,                 "a schema resolved by object name"],
      [qr/^CREATE INDEX \w+ ON \w+(?: USING btree)? \(\s*soundex\(name\) \);/m, "an unqualified soundex index"],
      [qr/CHECK \(st_(?:ndims|srid)\(the_geom\)/,               "an unqualified geometry predicate"],
      [qr/CHECK \(geometrytype\(the_geom\)/,                    "an unqualified geometry predicate"]) {
    $s =~ $bad->[0] and fail("script $file still has $bad->[1] after the rewrite");
  }
  open my $out, '>', $path or fail("$file: $!");
  print $out $s;
  close $out;
}
$changed > 0 or fail("the rewrite changed nothing; the scripts are not what it expects");
print "postgis-qualify: PostgreSQL $major, " . scalar(@order) . " scripts, $changed references qualified\n";
