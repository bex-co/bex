#!/usr/bin/perl
# pg_duckdb-qualify.pl <pg_duckdb.so>
#
# pg_duckdb looks its foreign servers up with two catalog queries of its own, in
# any session of a database that has the extension, as whoever runs the
# session's statement: the bootstrap superuser while pgextwlist creates or
# updates an extension (ADR092 D3). Unlike its other queries, these two run with
# the session's search_path and name neither the catalog's tables nor its
# operators. This writes both with pg_catalog's, in the library upstream built:
# each replacement selects the same rows and is no longer than the text it
# replaces, whose place it takes, padded with spaces. Drop it once a pg_duckdb
# release carries the same change. A release that words a query otherwise fails
# the build here; check.sh's owner_lures gate proves the result.
use strict;
use warnings;

my $tables = 'FROM pg_catalog.pg_foreign_server s,pg_catalog.pg_foreign_data_wrapper w';
my @queries = (
  ["\n\t\tSELECT fs.oid\n\t\tFROM pg_foreign_server fs\n"
     . "\t\tINNER JOIN pg_foreign_data_wrapper fdw ON fdw.oid = fs.srvfdw\n"
     . "\t\tWHERE fdw.fdwname = 'duckdb' AND fs.srvtype = 'motherduck';\n\t",
   "SELECT s.oid $tables WHERE(w.oid,fdwname,srvtype)OPERATOR(pg_catalog.=)(srvfdw,'duckdb','motherduck')"],
  ["\n\t\tSELECT\n\t\t\tfs.oid as server_oid\n\t\tFROM pg_foreign_server fs\n"
     . "\t\tINNER JOIN pg_foreign_data_wrapper fdw ON fdw.oid = fs.srvfdw\n"
     . "\t\tWHERE fdw.fdwname = 'duckdb' AND fs.srvtype != 'motherduck' AND fs.srvtype != 'foreign_table';\n\t",
   "SELECT s.oid $tables WHERE(w.oid,fdwname)OPERATOR(pg_catalog.=)(srvfdw,'duckdb')"
     . "AND srvtype OPERATOR(pg_catalog.<>)ALL('{motherduck,foreign_table}')"],
);

my $path = shift or die "usage: pg_duckdb-qualify.pl <pg_duckdb.so>\n";
open my $in, '<:raw', $path or die "$path: $!\n";
my $library = do { local $/; <$in> };
close $in;
for my $query (@queries) {
  my ($old, $new) = @$query;
  length $new <= length $old or die "pg_duckdb-qualify: a replacement is longer than its query\n";
  my $found = () = $library =~ /\0\Q$old\E\0/g;
  $found == 1 or die "pg_duckdb-qualify: $path holds the query $found times, want once:$old\n";
  $library =~ s/\0\Q$old\E\0/"\0" . $new . ' ' x (length($old) - length $new) . "\0"/e;
}
open my $out, '>:raw', $path or die "$path: $!\n";
print $out $library;
close $out or die "$path: $!\n";
print "pg_duckdb-qualify: " . scalar(@queries) . " queries name pg_catalog\n";
