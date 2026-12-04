#!/usr/bin/env python3
"""Public GitHub profile metrics; standard library only."""
import argparse
import collections
import datetime as dt
import html
import json
import os
from pathlib import Path
import re
import sys
import tempfile
import time
import urllib.request
import urllib.error

API = 'https://api.github.com'
THEMES = {'dark': ('#0d1117','#c9d1d9','#39ff14','#30363d'), 'light': ('#ffffff','#24292f','#116329','#d0d7de')}
COLORS = ['#238636','#2ea043','#56d364','#7ee787','#16803c','#8b949e']

def request(path, token, payload=None):
    url = API + path
    headers = {'Accept':'application/vnd.github+json','User-Agent':'profile-metrics','X-GitHub-Api-Version':'2022-11-28'}
    if token: headers['Authorization'] = 'Bearer ' + token
    if payload is not None: headers['Content-Type'] = 'application/json'
    req = urllib.request.Request(url, headers=headers, data=None if payload is None else json.dumps(payload).encode())
    for attempt in range(3):
        try:
            with urllib.request.urlopen(req, timeout=30) as response:
                result = json.load(response)
            if isinstance(result, dict) and result.get('errors'):
                raise RuntimeError('GraphQL returned errors; refusing partial data')
            return result
        except urllib.error.HTTPError as exc:
            if exc.code not in (429,500,502,503,504) or attempt == 2:
                raise RuntimeError(f'GitHub API HTTP {exc.code}: {path}') from None
        except (urllib.error.URLError, TimeoutError):
            if attempt == 2: raise RuntimeError('GitHub API connection failed') from None
        time.sleep(2 ** attempt)


def collect(user, token):
    repos = []
    for page in range(1, 1001):
        batch = request(f'/users/{user}/repos?type=owner&per_page=100&page={page}', token)
        repos.extend(r for r in batch if not r['private'] and r['owner']['login'].lower() == user.lower())
        if len(batch) < 100: break
    else: raise RuntimeError('Repository pagination limit reached')
    languages = collections.Counter()
    for repo in repos:
        if not repo['fork'] and not repo['archived']:
            languages.update(request(f'/repos/{user}/{repo["name"]}/languages', token))
    # Public-only activity: query WITHOUT authentication is not supported by GraphQL.
    # Use public repository contribution records, explicitly filtering visibility.
    # Calendar totals can include anonymous private activity, so do not use them.
    today = dt.datetime.now(dt.timezone.utc).date()
    start = today - dt.timedelta(days=364)
    query = '''query($login:String!, $from:DateTime!, $to:DateTime!) {
      user(login:$login) { contributionsCollection(from:$from,to:$to) {
        commitContributionsByRepository(maxRepositories:100) {
          repository { isPrivate visibility }
          contributions(first:100) { nodes { occurredAt commitCount } pageInfo { hasNextPage } }
        }
      } }
    }'''
    # Per-repository connections have no independent cursor in this query.
    # Fail closed on truncation instead of publishing misleading totals.
    data = request('/graphql', token, {'query':query,'variables':{'login':user,'from':start.isoformat()+'T00:00:00Z','to':today.isoformat()+'T23:59:59Z'}})
    groups = data['data']['user']['contributionsCollection']['commitContributionsByRepository']
    if len(groups) >= 100: raise RuntimeError('Contribution repository limit reached')
    days = collections.Counter()
    for group in groups:
        repo = group['repository']
        if repo['isPrivate'] or repo['visibility'] != 'PUBLIC': continue
        connection = group['contributions']
        if connection['pageInfo']['hasNextPage']: raise RuntimeError('Contribution pagination limit reached')
        for node in connection['nodes']:
            date = dt.date.fromisoformat(node['occurredAt'][:10])
            if start <= date <= today: days[date] += node['commitCount']
    return repos, languages, days, start, today


def streaks(days, start, today):
    longest = run = 0
    for i in range((today-start).days+1):
        run = run+1 if days.get(start+dt.timedelta(days=i),0)>0 else 0
        longest = max(longest,run)
    date = today if days.get(today,0) else today-dt.timedelta(days=1)
    current = 0
    while date >= start and days.get(date,0)>0:
        current += 1; date -= dt.timedelta(days=1)
    return current,longest


def render(title, rows, theme, footer, bars=None):
    bg,fg,accent,border = THEMES[theme]
    height = 70 + len(rows)*31 + (24 if bars else 0)
    def txt(x,y,value,color=fg,size=14,anchor='start'):
        return f'<text x="{x}" y="{y}" fill="{color}" font-size="{size}" text-anchor="{anchor}">{html.escape(str(value))}</text>'
    parts = [f'<svg xmlns="http://www.w3.org/2000/svg" width="480" height="{height}" viewBox="0 0 480 {height}" role="img">',f'<title>{html.escape(title)}</title>',f'<rect x="1" y="1" width="478" height="{height-2}" rx="12" fill="{bg}" stroke="{border}"/>','<g font-family="monospace">',txt(20,30,title,accent,19)]
    y=58
    if bars:
        x=20
        for fraction,color in bars:
            w=440*fraction
            parts.append(f'<rect x="{x:.3f}" y="45" width="{w:.3f}" height="9" fill="{color}"/>'); x+=w
        y+=24
    for label,value in rows:
        parts.extend([txt(20,y,label),txt(460,y,value,accent,14,'end')]); y+=31
    parts.extend([txt(20,height-12,footer,fg,10),'</g></svg>'])
    return '\n'.join(parts)+'\n'


def generate(data):
    repos, languages, days, start, today = data
    current,longest = streaks(days,start,today)
    total=sum(languages.values())
    top=languages.most_common(5)
    remaining=total-sum(v for _,v in top)
    if remaining: top.append(('Other',remaining))
    langrows=[(k,f'{v/total:.1%}') for k,v in top] if total else [('No eligible language data','—')]
    bars=[(v/total,COLORS[i]) for i,(_,v) in enumerate(top)] if total else None
    cards={
        'github-stats':('Engineering Stats',[('Public repositories',len(repos)),('Stars on public repositories',sum(r['stargazers_count'] for r in repos)),('Public commit contributions',sum(days.values()))],'Public data | commits: last 365 UTC days',None),
        'top-languages':('Top Languages',langrows,'Code bytes | excludes forks and archived repositories',bars),
        'activity':('Commit Activity',[('Current streak (days)',current),('Longest streak (days)',longest),('Active days',sum(v>0 for v in days.values())),('Commit contributions',sum(days.values()))],'Public commit activity | last 365 UTC days',None)}
    return {f'{name}-{theme}.svg':render(title,rows,theme,footer,b) for name,(title,rows,footer,b) in cards.items() for theme in THEMES}


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--user',default=os.getenv('GITHUB_REPOSITORY_OWNER','sherzot'))
    parser.add_argument('--output',type=Path,default=Path('dist'))
    args=parser.parse_args()
    if not re.fullmatch(r'[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?',args.user): parser.error('Invalid GitHub username')
    token=os.getenv('GITHUB_TOKEN')
    if not token: parser.error('GITHUB_TOKEN is required for GraphQL')
    artifacts=generate(collect(args.user,token))
    args.output.mkdir(parents=True,exist_ok=True)
    with tempfile.TemporaryDirectory(dir=args.output) as temp:
        for name,content in artifacts.items(): (Path(temp)/name).write_text(content,encoding='utf-8')
        for name in artifacts: os.replace(Path(temp)/name,args.output/name)
    print(f'Generated {len(artifacts)} SVG files')

if __name__=='__main__':
    try: main()
    except (RuntimeError,KeyError,ValueError,OSError) as exc:
        print(f'Metrics generation failed: {exc}',file=sys.stderr); sys.exit(1)
