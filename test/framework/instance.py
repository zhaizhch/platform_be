from __future__ import annotations

import abc
import time

from . import expose as exp
from . import instance_meta


class Instance(abc.ABC):
    """ Instance is an object lived in pytest Context
        This is an Abstract Base Class """

    def __init__(self, meta: instance_meta.InstanceMeta):
        self._meta = meta

        self._exposes = None

    @property
    def name(self):
        return self._meta.name

    @property
    def kind(self):
        return self._meta.kind

    @property
    def meta(self):
        return self._meta.meta

    @ abc.abstractclassmethod
    def create(meta: dict, ctx):
        raise NotImplementedError()

    @ abc.abstractmethod
    def create_exposes(self) -> dict[str, exp.Expose]:
        raise NotImplementedError()

    @ abc.abstractmethod
    def destroy(self):
        raise NotImplementedError()

    def expose(self, name, cls) -> exp.Expose:
        if self._exposes is None:
            self._exposes = self.create_exposes()
        assert name in self._exposes

        result = self._exposes[name]

        if cls is not None:
            assert isinstance(result, cls)

        return result

    def all_exposes(self) -> dict[str, exp.Expose]:
        """ return all the exposed objects """
        if self._exposes is None:
            self._exposes = self.create_exposes()
        return self._exposes

    def wait_ready(self, interval: float = 0.2, timeout: float = 5):
        exp.Expose.wait_ready(
            self.name, self.all_exposes(), interval, timeout)


class Startable(abc.ABC):
    """ An interface to describe startable instances """

    @ abc.abstractmethod
    def start(self):
        raise NotImplementedError()


class Resetable(abc.ABC):
    """ An interface to describle resettable instances.

        The instance in global/session will reset before running the case.
    """

    @abc.abstractmethod
    def reset(self, ctx):
        raise NotImplementedError()


class HealthCheckable(abc.ABC):
    @abc.abstractclassmethod
    def health(self) -> bool:
        raise NotImplementedError()

    def wait_health(self, interval=0.2, timeout=8.0):
        start = time.time()
        while True:
            elapsed = time.time() - start
            if elapsed > timeout:
                msg = f"{self.name} is not ready."
                raise TimeoutError(msg)

            if self.health():
                return

            time.sleep(interval)


class InstanceFactory:
    """ An entry point to create all the Instance used in pytest context."""

    # kind -> class
    # registered in __init__.py
    _RegisteredClass = {}

    @staticmethod
    def register(name, cls):
        InstanceFactory._RegisteredClass[name] = cls

    @ staticmethod
    def instance_class(kind: str):
        """ return the class object of the kind """
        if kind not in InstanceFactory._RegisteredClass:
            raise Exception(f"unknown package kind: {kind}")

        return InstanceFactory._RegisteredClass[kind]

    @ staticmethod
    def create(meta: instance_meta.InstanceMeta, ctx) -> Instance:
        """ create an instance """
        cls = InstanceFactory.instance_class(meta.kind)
        return cls.create(meta, ctx)
