#!/usr/bin/env python3
"""Hill-climbing tuner. Candidate weights play against the incumbent (and snork fillers
in multi-snake modes) on identical seeds; candidate replaces incumbent if it wins clearly.
usage: tune.py MODE [iterations]"""
import json, os, random, subprocess, sys, time, re, math, concurrent.futures as cf
ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), '..'))
CLI = f'{ROOT}/bin/battlesnake'; SNAKE = f'{ROOT}/bin/snake'
WFILE = f'{ROOT}/engine/weights.json'
MODE = sys.argv[1]; ITERS = int(sys.argv[2]) if len(sys.argv) > 2 else 1000
BASEPORT = {'duel': 8100, 'standard': 8200, 'royale': 8300, 'constrictor': 8400}[MODE]
CFG = {
  'duel':        dict(rules='standard', map='standard', fill=[], games=40, par=5, need=0.56),
  'standard':    dict(rules='standard', map='standard', fill=['http://127.0.0.1:5011', 'http://127.0.0.1:5012'], games=40, par=3, need=3),
  'royale':      dict(rules='royale', map='royale', fill=['http://127.0.0.1:5011', 'http://127.0.0.1:5012'], games=40, par=3, need=3),
  'constrictor': dict(rules='constrictor', map='standard', fill=['http://127.0.0.1:5011', 'http://127.0.0.1:5012'], games=40, par=4, need=3),
}[MODE]
DEFAULTS = dict(Area=10, OppArea=10, Trap=60, OppTrap=40, LenDiff=60, LenCap=4, LenExtra=10, Food=6, Health=0.3,
                HazardCell=0.3, Starve=400, WantLen=2, HungerHP=40)
ADDITIVE = {'LenCap': 1, 'WantLen': 1, 'HungerHP': 10}
SKIP = {'constrictor': {'LenDiff', 'LenCap', 'LenExtra', 'Food', 'Health', 'Starve', 'WantLen', 'HungerHP', 'HazardCell'},
        'duel': {'HazardCell'}, 'standard': {'HazardCell'}, 'royale': set()}[MODE]
TIMEOUT = 120
LOG = open(f'{ROOT}/tools/tune_{MODE}.log', 'a')
def log(*a):
    s = time.strftime('%H:%M:%S ') + ' '.join(map(str, a)); print(s, flush=True); LOG.write(s + '\n'); LOG.flush()

def load():
    allw = json.load(open(WFILE))
    w = dict(DEFAULTS); w.update(allw.get(MODE, {})); return w
def save(w):
    allw = json.load(open(WFILE)); allw[MODE] = w
    json.dump(allw, open(WFILE, 'w'), indent=1, sort_keys=True)

def server(port, w):
    f = f'{ROOT}/tools/.w_{port}'
    open(f, 'w').write(','.join(f'{k}={v}' for k, v in w.items()))
    env = dict(os.environ, PORT=str(port), QUIET='1', WEIGHTS_FILE=f)
    p = subprocess.Popen([SNAKE], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    time.sleep(0.4); return p

def play(seed):
    lineup = [('cand', f'http://127.0.0.1:{BASEPORT}'), ('inc', f'http://127.0.0.1:{BASEPORT+1}')]
    lineup += [(f'f{i}', u) for i, u in enumerate(CFG['fill'])]
    random.Random(seed).shuffle(lineup)
    cmd = [CLI, 'play', '-W', '11', '-H', '11', '-g', CFG['rules'], '-m', CFG['map'], '-t', str(TIMEOUT), '-r', str(seed)]
    for n, u in lineup: cmd += ['-n', n, '-u', u]
    out = subprocess.run(cmd, capture_output=True, text=True).stderr
    m = re.search(r'\. (\S+) was the winner', out)
    return m.group(1) if m else 'draw'

def match(cand, inc):
    pc, pi = server(BASEPORT, cand), server(BASEPORT + 1, inc)
    try:
        seeds = [random.randrange(1 << 40) for _ in range(CFG['games'])]
        with cf.ThreadPoolExecutor(CFG['par']) as ex:
            res = list(ex.map(play, seeds))
    finally:
        pc.kill(); pi.kill()
    c = res.count('cand') + 0.5 * res.count('draw') * (MODE == 'duel')
    i = res.count('inc') + 0.5 * res.count('draw') * (MODE == 'duel')
    return c, i, res

inc = load()
names = [k for k in DEFAULTS if k not in SKIP]
log('start', MODE, inc)
for it in range(ITERS):
    cand = dict(inc)
    for k in random.sample(names, random.choice([1, 1, 2])):
        if k in ADDITIVE: cand[k] = max(0, cand[k] + random.choice([-1, 1]) * ADDITIVE[k])
        else: cand[k] = round(cand[k] * math.exp(random.gauss(0, 0.35)), 4)
    diff = {k: (inc[k], cand[k]) for k in cand if cand[k] != inc[k]}
    c, i, res = match(cand, inc)
    if MODE == 'duel': ok = c / max(1, c + i) >= CFG['need'] and c + i >= 10
    else: ok = c - i >= CFG['need']
    log(f'it {it} {diff} cand={c} inc={i} other={len(res)-res.count("cand")-res.count("inc")} {"ACCEPT" if ok else "reject"}')
    if ok:
        inc = cand; save(inc); log('new best', inc)
