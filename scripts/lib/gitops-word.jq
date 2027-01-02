# word(WHAT): a manifest field that a script hands to a command: one string,
# without a space, that no command reads as an option. Any other value stops the
# run, which names it WHAT. \A and \z, since ^ and $ match at every line.
def word($what):
  if type == "string" and test("\\A[A-Za-z0-9.][A-Za-z0-9._:/@-]*\\z") then .
  else "FAIL: \($what) is \(tojson), and a check takes only one plain word there\n" | halt_error(1) end;
