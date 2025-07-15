from __future__ import annotations

import abc
import time


class Expose(abc.ABC):

    @ abc.abstractproperty
    def kind(self) -> str:
        """ The kind of the exposed object """
        raise NotImplementedError()

    @ abc.abstractmethod
    def ready(self) -> bool:
        """ return whether the exposed object is ready """

    @abc.abstractmethod
    def make(self):
        """ Generated the exposed object """
        raise NotImplementedError()

    @abc.abstractmethod
    def info(self) -> dict[str, str]:
        raise NotImplementedError()

    @ staticmethod
    def wait_ready(owner, exposes: dict[str, Expose], interval: float = 0.2, timeout: float = 10):
        """ wait until all exposes enter ready status """
        not_ready = list(exposes.items())

        start = time.time()
        while len(not_ready) > 0:
            elapsed = time.time() - start
            if elapsed > timeout:
                names = ",".join([name for name, _ in not_ready])
                msg = f"{owner}'s expose objects:[{names}] are not ready."
                raise TimeoutError(msg)

            new_not_ready = []
            for (name, item) in not_ready:
                if not item.ready():
                    new_not_ready.append((name, item))
                    item.make()
            not_ready = new_not_ready

            if len(not_ready) > 0:
                time.sleep(interval)
