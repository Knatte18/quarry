# cart.py holds the shopping cart.
"""Shopping cart model.

Second paragraph of the module docstring.
"""

import functools


def total(items):
    """Return the sum of item prices."""

    def price(item):
        return item.price

    return sum(price(i) for i in items)


class Cart:
    """A cart of items.

    Holds lines.
    """

    @property
    @functools.cache
    def size(self) -> int:
        return len(self.items)

    async def checkout(
        self, *, retries: int = 3
    ) -> bool:
        def attempt():
            return True

        return attempt()

    if DEBUG:
        def dump(self):
            pass

    class Line(Base, metaclass=Meta):
        def cost(self):
            return 0


CONSTANT = 1
handler = lambda x: x
