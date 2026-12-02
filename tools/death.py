#!/usr/bin/env python3
"""Show the board right before snake NAME died, for each game file given."""
import json, sys
name = sys.argv[1]
def render(st):
    b = st['board']; W, H = b['width'], b['height']
    g = [['.' for _ in range(W)] for _ in range(H)]
    for h in b.get('hazards', []): g[h['y']][h['x']] = '~'
    for f in b['food']: g[f['y']][f['x']] = '*'
    for i, s in enumerate(b['snakes']):
        ch = 'M' if s['name'] == name else 'abcdefg'[i]
        for k, c in enumerate(s['body']):
            g[c['y']][c['x']] = ch.upper() if k == 0 else ch.lower()
    print('\n'.join(' '.join(r) for r in reversed(g)))
    print([(s['name'], s['health'], len(s['body'])) for s in b['snakes']])
for f in sys.argv[2:]:
    lines = [json.loads(l) for l in open(f)][1:-1]
    for i, st in enumerate(lines):
        if name not in [s['name'] for s in st['board']['snakes']]:
            print('=====', f, 'died at turn', st['turn'], 'win?', 'no')
            render(lines[i-2]); render(lines[i-1]); render(st)
            break
    else:
        print('=====', f, 'survived to', lines[-1]['turn'])
