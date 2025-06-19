""" A group of utility functions for MacOS """

import subprocess


def is_listening(pid, port):
    """ test whether a port is listening by some process (linux version) """

    args = ["lsof", f"-iTCP:{port}"]
    # COMMAND     PID      USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
    # calc-serv 69701      mxb   10u  IPv6 0x4aa3383b89f6ce1d      0t0  TCP *:10251 (LISTEN)
    with subprocess.Popen(args, stdout=subprocess.PIPE) as proc:
        proc.wait()
        for line in proc.stdout:
            parts = str(line).split()
            if len(parts) < 2:
                continue
            part = parts[1].strip()

            if part == f"{pid}":
                return True

        return False
