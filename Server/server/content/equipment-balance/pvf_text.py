"""Registered EQU text units; never parse an archive or rewrite enum values."""
import re
NUM=r'-?\d+(?:\.\d+)?'
HEAD=re.compile(r'(?m)^\[([^\]\r\n]+)\][ \t]*\r?$')
def units(text):
    strings=[(m.start(),m.end()) for m in re.finditer(r'`[^`]*`',text)]
    tags=[m for m in HEAD.finditer(text) if not any(a<=m.start()<b for a,b in strings)]
    out=[];i=0
    while i<len(tags):
        m=tags[i];tag=m[1]
        if tag.startswith('/'):i+=1;continue
        end=i+1;depth=0;close=None
        for j in range(end,len(tags)):
            if tags[j][1]==tag:depth+=1
            elif tags[j][1]=='/'+tag:
                if depth:depth-=1
                else:close=j;break
        if close is not None:
            end=close+1
            if tag=='if' and end<len(tags) and tags[end][1] in ('then','multiple then'):
                closer='/'+tags[end][1]
                end=next((j+1 for j in range(end+1,len(tags)) if tags[j][1]==closer),end)
        stop=tags[end].start() if end<len(tags) else len(text)
        out.append((tag,text[m.start():stop],m.start(),stop));i=end
    return out
def numbers(text):return [float(m[0]) for m in re.finditer(NUM,text)]
def payload(unit):return unit[unit.find('\n')+1:]
def leaves(text):
    out=[]
    for tag,u,a,b in units(text):
        if tag=='level linear ability':
            start=u.find('\n')+1
            out.extend((k,v,a+start+c,a+start+d,True) for k,v,c,d in units(u[start:u.rfind('[/level linear ability]')]))
        else:out.append((tag,u,a,b,False))
    return out
