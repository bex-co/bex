# Rewrites the one INSERT that loads spatial_ref_sys in a PostGIS extension
# script into INSERTs of at most `rows` rows each (500 unless -v rows=N), with
# the same rows, in the same order, and the same ON CONFLICT clause. Every
# other line is printed as it was.
#
# PostGIS 3.7 loads all 8,500 rows in one 7.2 MB statement. PostgreSQL keeps
# the parse trees of a whole extension script while it runs it, and running
# that one statement took as much again, so CREATE EXTENSION postgis peaked at
# about 110 MB of backend memory, which a 256 MiB Free plan beside its 64 MB of
# shared buffers cannot always spare (w6/331). In 500-row statements it peaks
# at about 68 MB.
#
# The layout is read strictly: the header and the clause exactly as below, one
# row per line, comment and blank lines between rows. Anything else fails, so a
# PostGIS release that changes it stops the image build instead of shipping SQL
# nobody read.
BEGIN {
  if (rows == "") rows = 500
  if (rows !~ /^[1-9][0-9]*$/) { print "rows must be a positive integer" > "/dev/stderr"; failed = 1; exit 1 }
  rows += 0
  header = "INSERT INTO \"spatial_ref_sys\" (\"srid\", \"auth_name\", \"auth_srid\", \"srtext\", \"proj4text\") VALUES"
  clause = "ON CONFLICT (srid) DO NOTHING;"
}

function fail(why) {
  printf "%s:%d: %s\n", FILENAME, FNR, why > "/dev/stderr"
  failed = 1
  exit 1
}

inserting && ($0 == "" || substr($0, 1, 2) == "--") { print; next }

inserting && substr($0, 1, 1) == "(" {
  if (last) fail("a row after the statement's last row")
  in_chunk++
  if (substr($0, length($0) - 1) == "),") {
    if (in_chunk == rows) {
      print substr($0, 1, length($0) - 1)
      print clause
      print header
      in_chunk = 0
      next
    }
  } else if (substr($0, length($0)) == ")") {
    last = 1
  } else {
    fail("a spatial_ref_sys row that does not end on its own line")
  }
  print
  next
}

inserting && $0 == clause {
  if (!last) fail("the spatial_ref_sys INSERT ends without its last row")
  inserting = 0
  print
  next
}

inserting { fail("an unexpected line in the spatial_ref_sys INSERT") }

index($0, "INSERT INTO \"spatial_ref_sys\"") == 1 && $0 != header {
  fail("a spatial_ref_sys INSERT in a layout this rewrite does not know")
}

$0 == header {
  if (seen) fail("a second spatial_ref_sys INSERT")
  seen = 1
  inserting = 1
  in_chunk = 0
  last = 0
}

{ print }

END {
  if (failed) exit 1
  if (inserting) fail("the spatial_ref_sys INSERT does not end")
}
