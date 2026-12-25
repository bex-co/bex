/*
 * Starts /usr/bin/dockerd as root for the agent image's uid 10001 (ADR104 D6,
 * w9-routine/m1116). gVisor ignores setuid bits but honours file capabilities,
 * so the image gives this binary cap_setuid and cap_setgid. Root here is root
 * inside the session's own gVisor sandbox: anyone who can use a Docker daemon
 * has it anyway, and what bounds a sandbox is outside it (the node, Cilium).
 * It runs that one program and nothing else, with a PATH the caller cannot set.
 */
#include <grp.h>
#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>

int main(int argc, char **argv) {
  (void)argc;
  if (setgroups(0, NULL) != 0 || setgid(0) != 0 || setuid(0) != 0) {
    perror("dockerd: this sandbox cannot start Docker");
    return 1;
  }
  setenv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", 1);
  setenv("HOME", "/root", 1);
  argv[0] = "/usr/bin/dockerd";
  execv(argv[0], argv);
  perror(argv[0]);
  return 127;
}
