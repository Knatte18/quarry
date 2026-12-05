from typing import overload


@overload
def only(x: int) -> int: ...


@overload
def only(x: str) -> str: ...


def kept():
    pass
