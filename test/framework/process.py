""" Define class process """

import time
import subprocess
import os


class Process:
    """ A process in operating system """

    def __init__(self, name, start, stop, cwd, logdir, need_logs=True, shell=True, env=None):
        self._name = name

        self._process = None
        self._pid = None

        self._start_cmd = start
        self._stop_cmd = stop
        self._shell = shell
        self._env = env

        self._cwd = cwd

        self._stdout, self._stderr = None, None
        if need_logs:
            self._logdir = logdir

            lower_name = self._name
            stdout_file = self._logdir.joinpath(f"{lower_name}.stdout")
            self._stdout = open(stdout_file, mode="w+", encoding="utf-8")

            stderr_file = self._logdir.joinpath(f"{lower_name}.stderr")
            self._stderr = open(stderr_file, mode="w+", encoding="utf-8")

    def __del__(self):
        self.stop()

    def _start_args(self):
        args = []
        args.extend(self._start_cmd["cmds"])
        if "subcmds" in self._start_cmd:
            subcmds = self._start_cmd["subcmds"]
            args.extend(subcmds)
        if "flags" in self._start_cmd:
            flags = self._start_cmd["flags"]
            assert isinstance(flags, dict)

            for key, value in flags.items():
                args.append(f"--{key}={value}")

        return args

    def _get_env(self):
        """获取进程环境变量"""
        # 只保留最基本的环境变量
        env = {
            'PATH': os.environ.get('PATH', ''),
            'HOME': os.environ.get('HOME', ''),
        }

        if self._env:
            env.update(self._env)

        return env

    def start(self, timeout=10):
        """ start the process """
        start_args = self._start_args()
        if self._shell:
            start_args = " ".join(start_args)

        self._process = subprocess.Popen(start_args,
                                         cwd=self._cwd,
                                         stdout=self._stdout,
                                         stderr=self._stderr,
                                         shell=self._shell,
                                         env=self._get_env())
        self._pid = self._process.pid


    def stop(self, wait_time=0.05):
        """ stop the process """
        if self._process is None:
            return 0

        if self._stdout is not None:
            self._stdout.flush()

        if self._stderr is not None:
            self._stderr.flush()

        if self._process.returncode is None:
            self._process.terminate()

        self._process.poll()
        while self._process.returncode is None:
            time.sleep(wait_time)
            self._process.kill()
            self._process.poll()

        retcode = self._process.returncode
        self._process = None

        return retcode

    @property
    def pid(self):
        assert self._process is not None, "forget to start the process?"

        return self._process.pid

    def set_stdout(self, stdout_file):
        if self._stdout:
            self._stdout.close()
        self._stdout = open(stdout_file, mode="w+", encoding="utf-8")

    def update_env(self, new_env):
        if self._env:
            self._env.update(new_env)
        else:
            self._env = new_env