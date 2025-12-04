""" Define the platformctl tool. """
import time
import logging

from . import utils
from . import process
from . import instance
from . import expose as exp

class PlatformctlCLI(instance.Instance, instance.Startable):
    """ The platformctl CLI instance """

    def __init__(self, inst_meta, ctx):
        super(PlatformctlCLI, self).__init__(inst_meta)

        # Commands
        self._start_command = inst_meta.commands['start']
        logging.info(f"platformctl start command: {' '.join(self._start_command)}")

        self._logdir = ctx.logdir
        self._logdir.mkdir(parents=True, exist_ok=True)
        self._process = process.Process(name=self.name,
                                        start=self._start_command,
                                        stop=None,
                                        cwd=ctx.cwd,
                                        logdir=self._logdir,
                                        shell=False)

    def create(meta, ctx):
        return PlatformctlCLI(meta, ctx)

    def destroy(self):
        if self._process is not None:
            self._process.stop()

    def start(self, timeout=30):
        """ start the server """
        self._process.start()
        self.wait_ready(interval=0.2, timeout=timeout)

    def create_exposes(self) -> dict[str, exp.Expose]:
        return {}

    def set_stdout(self,stdout_file):
        self._process.set_stdout(stdout_file)
