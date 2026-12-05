"""Overloads, property accessors and redefinitions."""

import typing
from typing import overload


@overload
def parse(x: int) -> int: ...


@typing.overload
def parse(x: str) -> str: ...


def parse(x):
    return x


class Temperature:
    @property
    def celsius(self):
        return self._c

    @celsius.setter
    def celsius(self, value):
        self._c = value

    @celsius.deleter
    def celsius(self):
        del self._c


if FAST:
    def pick():
        return 1
else:
    def pick():
        return 2
