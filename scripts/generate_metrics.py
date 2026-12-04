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
# Shared profile theme tokens — align dynamic metrics with assets/*.svg.
# Dark: deep navy + emerald. Light: pale neutral + restrained teal.
THEMES = {
    'dark': ('#0B1020', '#F8FAFC', '#5EEAD4', '#3A6966'),
    'light': ('#F4F8FA', '#102335', '#0F766E', '#BDD6DB'),
}
COLORS = ['#0F766E', '#059669', '#10B981', '#34D399', '#5EEAD4', '#94A3B8']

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
    parts = [f'<svg xmlns="http://www.w3.org/2000/svg" width="480" height="{height}" viewBox="0 0 480 {height}" role="img">',f'<title>{html.escape(title)}</title>',f'<rect x="1" y="1" width="478" height="{height-2}" rx="12" fill="{bg}" stroke="{border}"/>','<g font-family="Arial, Helvetica, sans-serif">',txt(20,30,title,accent,19)]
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



def render_dashboard(data, theme):
    """Render one aligned, accessible SVG dashboard using verified public aggregates."""
    repos, languages, days, start, today = data
    bg, fg, accent, border = THEMES[theme]
    surface = '#102335' if theme == 'dark' else '#FFFFFF'
    muted = '#94A3B8' if theme == 'dark' else '#475569'
    track = '#213547' if theme == 'dark' else '#DCEAE8'
    current, longest = streaks(days, start, today)
    total = sum(languages.values())
    top = languages.most_common(5)
    other = total - sum(count for _, count in top)
    if other:
        top.append(('Other', other))

    def text(x, y, content, *, size=18, color=None, anchor='start', weight='normal'):
        return (f'<text x="{x}" y="{y}" fill="{color or fg}" font-size="{size}" '
                f'font-weight="{weight}" text-anchor="{anchor}">{html.escape(str(content))}</text>')

    def panel(x, y, w, h):
        return f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="16" fill="{surface}" stroke="{border}"/>'

    parts = ['<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 450" width="1000" height="450" role="img" aria-labelledby="dashboard-title dashboard-desc">',
             '<title id="dashboard-title">GitHub Engineering Analytics</title>',
             '<desc id="dashboard-desc">Public repository, language, and commit activity statistics over the last 365 UTC days.</desc>',
             ('<defs><linearGradient id="dashboard-bg" x1="0" y1="0" x2="1" y2="1">'
              f'<stop offset="0" stop-color="{bg}"/>'
              f'<stop offset="1" stop-color="{"#064E3B" if theme == "dark" else "#E8F5F1"}"/>'
              '</linearGradient></defs>'),
             '<rect width="1000" height="450" rx="18" fill="url(#dashboard-bg)"/>',
             f'<rect width="7" height="450" rx="3.5" fill="{accent}"/>',
             '<g font-family="Arial, Helvetica, sans-serif">',
             text(30, 41, 'GITHUB / ENGINEERING ANALYTICS', size=25, color=accent, weight='bold'),
             text(970, 39, 'PUBLIC DATA', size=13, color=muted, anchor='end'),
             panel(24, 66, 454, 160), panel(24, 240, 454, 170), panel(492, 66, 484, 344),
             text(46, 102, 'Engineering Stats', size=22, color=accent, weight='bold'),
             text(46, 271, 'Commit Activity', size=22, color=accent, weight='bold'),
             text(516, 102, 'Top Languages', size=22, color=accent, weight='bold')]
    stat_rows = [('Public repositories', len(repos)),
                 ('Repository stars', sum(repo['stargazers_count'] for repo in repos)),
                 ('Public commits (365d)', sum(days.values()))]
    for i, (label, value) in enumerate(stat_rows):
        y = 140 + 35 * i
        parts.extend([text(46, y, label, size=17), text(450, y, value, size=18, color=accent, anchor='end', weight='bold')])
    activity_rows = [('Current streak (days)', current),
                     ('Longest streak (days)', longest),
                     ('Active days (365d)', sum(value > 0 for value in days.values())),
                     ('Commit contributions', sum(days.values()))]
    for i, (label, value) in enumerate(activity_rows):
        y = 301 + 30 * i
        parts.extend([text(46, y, label, size=16), text(450, y, value, size=17, color=accent, anchor='end', weight='bold')])
    if not total:
        parts.append(text(516, 157, 'No eligible language data', size=17, color=muted))
    else:
        for i, (name, byte_count) in enumerate(top):
            y = 141 + 43 * i
            ratio = byte_count / total
            parts.extend([text(516, y, name, size=17),
                          text(950, y, f'{ratio:.1%}', size=17, color=accent, anchor='end'),
                          f'<rect x="516" y="{y+10}" width="434" height="7" rx="3" fill="{track}"/>',
                          f'<rect x="516" y="{y+10}" width="{434 * ratio:.3f}" height="7" rx="3" fill="{COLORS[i]}"/>'])
    parts.extend([text(30, 438, 'PUBLIC REPOSITORIES  /  365 UTC DAYS', size=11, color=muted),
                  text(970, 438, 'FORKS + ARCHIVED EXCLUDED FROM LANGUAGES', size=11, color=muted, anchor='end'),
                  '</g></svg>'])
    return '\n'.join(parts) + '\n'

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
    artifacts = {f'{name}-{theme}.svg':render(title,rows,theme,footer,b) for name,(title,rows,footer,b) in cards.items() for theme in THEMES}
    artifacts.update({f'dashboard-{theme}.svg':render_dashboard(data, theme) for theme in THEMES})
    return artifacts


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
