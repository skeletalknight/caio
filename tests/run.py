#!/usr/bin/env python3
"""Runs the tests that need no real CLI and no server. Most of them replay a situation in which caio once did harm: keys that
went to the wrong session, a session opened twice, and so on.

    tests/run.py            run everything
    tests/run.py focus      run the tests whose name contains a word
    tests/run.py 1/2        run the first half, so that two shells can share the work
"""

import ast
import collections
import glob
import importlib
import os
import shutil
import sys
import time
import traceback
from concurrent.futures import ThreadPoolExecutor, as_completed

from phone import can_seal
from world import HERE, World

SEAL = can_seal()
homes = []


def collect():
    """All tests by name. Of two functions with one name Python silently keeps the last, so that is an error."""
    tests, names = {}, collections.Counter()
    for path in sorted(glob.glob(f'{HERE}/test_*.py')):
        module = importlib.import_module(os.path.basename(path)[:-3])
        for f in ast.parse(open(path).read()).body:
            if isinstance(f, ast.FunctionDef) and f.name.startswith('test_'):
                names[f.name] += 1
                test = tests[f.name] = getattr(module, f.name)
                if getattr(test, 'sealed', False):
                    tests[f.name.replace('phone', 'phone_sealed', 1)] = test
    twice = [name for name, n in names.items() if n > 1]
    assert not twice, f'several tests are called {twice}'
    return tests


def run(name, test):
    if '_sealed' in name and not SEAL:
        return True, f'skip  {name[5:].replace("_", " ")}: it needs Node.js 22'
    w = World(name, machine=name.startswith('test_far'), others=('hub', 'mac', 'deep') if name.startswith('test_relay') else (), sealed='_sealed' in name)
    homes.append(w.home)
    title, began = name[5:].replace('_', ' '), time.time()
    try:
        test(w)
        return True, f'ok    {title} ({time.time() - began:.1f} s)'
    except Exception as e:
        try:
            screen = '\n'.join('      | ' + line for line in w.screen() if line.strip(' │'))
        except RuntimeError:
            screen = ''
        gone = ''.join(f'      ~ {time.time() - at:.0f} s ago: {text}\n' for text, at in list(w.said.items())[-12:] if text not in screen)
        got = ''.join(f'      > {os.path.relpath(f, w.home)}: {open(f, "rb").read().decode(errors="replace")!r}\n' for f in sorted(glob.glob(f'{w.home}/**/typed-*', recursive=True)))
        at = next((f'{os.path.basename(t.filename)}:{t.lineno}: {t.line}' for t in reversed(traceback.extract_tb(e.__traceback__)) if os.path.basename(t.filename).startswith('test_')), '')
        return False, f'FAIL  {title}: {e}\n      at {at}\n{gone}{got}{screen}'
    finally:
        w.close()


def main():
    words = [a for a in sys.argv[1:] if '/' not in a]
    part, parts = next(([int(n) for n in a.split('/')] for a in sys.argv[1:] if '/' in a), (1, 1))
    tests = [(n, t) for n, t in collect().items() if (not words or any(x in n for x in words))][part - 1::parts]
    with ThreadPoolExecutor(8 // min(parts, 8) + 2) as pool:  # they mostly wait
        results = []
        for done in as_completed([pool.submit(run, *t) for t in tests]):
            results.append(done.result()[0])
            print(done.result()[1], flush=True)
    time.sleep(2.5)  # what runs in the background ends when it finds its home gone, and can write a last file before
    for home in homes:
        shutil.rmtree(home, ignore_errors=True)
    print(f'\n{results.count(True)} passed, {results.count(False)} failed')
    sys.exit(results.count(False) > 0)


if __name__ == '__main__':
    main()
