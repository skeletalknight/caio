#!/usr/bin/env python3
"""Makes the pictures in docs/images: the name of the program, and the films in the README in both languages.

    scripts/pictures.py                 all of them, which takes about ten minutes
    scripts/pictures.py logo find zh    only these, and only in Chinese

caio really runs in them, in a home directory of their own; the sessions are made up, and scripts/film/actor.py plays the
CLIs. So they show the present interface and nobody's work. They need macOS with Chrome, for the letters, and ffmpeg with SVT-AV1.
"""

import concurrent.futures
import os
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
IMAGES = ROOT + '/docs/images'
FILMS = 'hero', 'find', 'switch', 'takeover', 'machines', 'phone'
sys.path.insert(0, ROOT + '/scripts/film')


def film(name, language):
    os.makedirs(f'{IMAGES}/{language}', exist_ok=True)
    r = subprocess.run([sys.executable, f'{ROOT}/scripts/film/stories.py', name, language, f'{IMAGES}/{language}/{name}'], capture_output=True, text=True)
    return r.returncode, (r.stdout + r.stderr).strip()


if __name__ == '__main__':
    asked = sys.argv[1:]
    languages = [v for v in ('zh', 'en') if v in asked] or ['zh', 'en']
    names = [v for v in asked if v not in ('zh', 'en')] or ['logo', *FILMS]
    if 'logo' in names:
        import logo
        for theme in logo.COLOURS:
            logo.draw(f'{IMAGES}/logo-{theme}.svg', theme)
    failed = 0
    with concurrent.futures.ThreadPoolExecutor(2) as pool:
        for code, said in pool.map(lambda job: film(*job), [(n, v) for n in names if n != 'logo' for v in languages]):
            print(said, flush=True)
            failed += code != 0
    sys.exit(failed)
