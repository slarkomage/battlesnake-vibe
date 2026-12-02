#!/usr/bin/env python3
"""Run many local battlesnake games in parallel and tally results.
usage: arena.py --games 40 --par 4 --timeout 300 --mode standard NAME=URL NAME=URL [...]"""
import argparse, subprocess, random, re, concurrent.futures as cf, collections, os, sys
CLI = os.path.join(os.path.dirname(__file__), '..', 'bin', 'battlesnake')
ap = argparse.ArgumentParser()
ap.add_argument('--games', type=int, default=20)
ap.add_argument('--par', type=int, default=4)
ap.add_argument('--timeout', type=int, default=300)
ap.add_argument('--mode', default='standard')
ap.add_argument('--map', default='standard')
ap.add_argument('--size', type=int, default=11)
ap.add_argument('snakes', nargs='+')
a = ap.parse_args()
sn = [s.split('=', 1) for s in a.snakes]
def play(seed):
    cmd = [CLI, 'play', '-W', str(a.size), '-H', str(a.size), '-g', a.mode, '-m', a.map, '-t', str(a.timeout), '-r', str(seed)]
    order = sn[:]; random.Random(seed).shuffle(order)
    for n, u in order: cmd += ['-n', n, '-u', u]
    out = subprocess.run(cmd, capture_output=True, text=True).stderr
    m = re.search(r'Game completed after (\d+) turns\. (.*) was the winner', out)
    if m: return m.group(2), int(m.group(1)), seed
    m = re.search(r'Game completed after (\d+) turns\. It was a draw', out)
    if m: return 'DRAW', int(m.group(1)), seed
    sys.stderr.write(out[-600:]); return 'ERR', 0, seed
res = collections.Counter(); turns = []
with cf.ThreadPoolExecutor(a.par) as ex:
    for w, t, seed in ex.map(play, [random.randrange(1 << 40) for _ in range(a.games)]):
        res[w] += 1; turns.append(t)
        print(w, t, seed, flush=True)
print('RESULT', dict(res), 'avg turns', sum(turns) / max(1, len(turns)))
