import os
import json,re,zlib,random,time,sys,torch,collections
D=os.path.join(os.path.dirname(os.path.abspath(__file__)),"data")
G=lambda k,d: type(d)(os.environ.get(k,d))
CMIN=G("CMIN",3); CMAX=G("CMAX",5); WB=G("WB",1); RW=G("RW",3); LR=G("LR",0.01); LS=G("LS",0.0); AUGN=G("AUGN",1)
NB=1<<int(sys.argv[1]); DIM=int(sys.argv[2]); EP=int(sys.argv[3]); SEEDS=int(sys.argv[4]) if len(sys.argv)>4 else 1
ANSI=re.compile(r"\x1b\[[0-9;]*m")
KLOG=re.compile(r"^[IWEF]\d{4} [\d:.]+\s+\d+ [^\]]+\] ")
def clean(s):
    s=ANSI.sub("",s).strip()
    if s.startswith("{"):
        try:
            d=json.loads(s); m=[str(d[k]) for k in ("msg","message","error","err","exception") if k in d]
            if m: s=" ".join(m)
        except Exception: pass
    m=re.search(r'(?:^|\s)(?:msg|message|error|err)="((?:[^"\\]|\\.)*)"',s)
    if m: s=m.group(1)
    return KLOG.sub("",s)
FRAME=re.compile(r'^(at [\w$.<>/]+[\w$<>]\(.*\)|at [\w$.<>/]+\.(java|kt|scala|js|ts|cs):\d+|at .*\((/|[a-z]:).*:\d+(:\d+)?\)|file ".*", line \d+|goroutine \d+ \[|[\w./-]+\.go:\d+( \+0x[0-9a-f]+)?$|note: run with `?rust_backtrace|\.\.\. \d+ more$|caused by: *$|traceback \(most recent call last\):$|\+ \S)', re.I)
LVL=G("LVL",1); LVLW=G("LVLW",10)
LN={"trace":"debug","debug":"debug","info":"info","notice":"info","log":"info","i":"info","warn":"warn","warning":"warn","w":"warn","error":"error","err":"error","e":"error","fatal":"fatal","critical":"fatal","panic":"fatal","severe":"fatal","f":"fatal","crit":"fatal"}
def level(s):
    s=ANSI.sub("",s).strip(); v=None
    if s.startswith("{"):
        try:
            d=json.loads(s); v=next((str(d[k]) for k in ("level","severity","lvl","log.level","levelname") if k in d),None)
        except Exception: pass
    if v is None:
        m=re.search(r'\blevel=(\w+)',s) or re.match(r'([IWEF])\d{4} ',s) or re.search(r'\b(TRACE|DEBUG|INFO|NOTICE|WARN|WARNING|ERROR|FATAL|CRITICAL|PANIC|SEVERE)\b',s[:60])
        v=m and m.group(1)
    return LN.get(str(v).lower()) if v else None
STOPW={"level","lvl","error","err","info","warn","warning","debug","fatal","severity","msg","message","null","none","true","false","nil","undefined"}
def thin(s):
    s=ANSI.sub("",s)[:4000].rsplit(" ",1)[0] if len(s)>4000 else ANSI.sub("",s); w={x.lower() for x in re.findall(r"[^\W\d_]{2,}",s)}-STOPW
    return len(w)<2 and not re.search(r"[a-z][A-Z]",s)
def is_frame(s): return bool(FRAME.search(clean(s).strip().lower()))
def norm(s): return re.sub(r"\d+","0",clean(s).lower())
def feats(s):
    raw=s; s=norm(s); w=re.findall(r"[a-z_]+|[^\sa-z_0]",s); f=["w:"+x for x in w]+(["b:"+a+" "+b for a,b in zip(w,w[1:])] if WB else [])
    for x in w:
        x="<"+x+">"
        for n in range(CMIN,CMAX+1): f+=["c:"+x[i:i+n] for i in range(len(x)-n+1)]
    if LVL: f+=["l:"+str(level(raw))]*LVLW
    return [zlib.crc32(t.encode())%NB for t in f] or [0]
tk=lambda s:set(re.findall(r"[a-z]+",s.lower()))
tests={n:[json.loads(l) for l in open(f"{D}/{n}")] for n in ("test-fixtures.jsonl","test-fresh.jsonl","bigtest.jsonl")}
TT=[tk(r["line"]) for v in tests.values() for r in v]
def leak(s):
    a=tk(s); return a and any(len(a&b)/len(a|b)>=0.6 for b in TT)
real=[json.loads(l) for f in ("real-datastores.jsonl","real-runtimes.jsonl","real-hard.jsonl","real-round3.jsonl","real-round4.jsonl","real-round5.jsonl") for l in open(f"{D}/{f}")]
n0=len(real); real=[r for r in real if not leak(r["line"])]
random.seed(1); random.shuffle(real); k=len(real)//5; dev=real[:k]; realtr=real[k:]
syn=[]
for l in open(f"{D}/train.jsonl"):
    r=json.loads(l); u=r["messages"][0]["content"]
    if u.startswith("[log] "): syn.append({"line":u[6:],"class":json.loads(r["messages"][1]["content"])["class"]})
print(f"real {n0} kept {len(real)} (dropped {n0-len(real)} near test) dev {len(dev)} train real {len(realtr)} + synthetic {len(syn)}")
sys.path.insert(0,os.path.dirname(os.path.abspath(__file__)))
from fmt import variants, join_fields
rnd=random.Random(5); aug=[]
for _ in range(AUGN):
  for r in realtr+syn[::3]:
    lv=(rnd.choices(["info","debug","warn","error"],[60,10,15,15]) if r["class"]=="unknown" else rnd.choices(["error","warn","fatal","info"],[75,13,8,4]))[0] if LVL else "error"; v=variants(r["line"],rnd,lv); k=rnd.choice(list(v)); aug.append({"line":v[k],"class":r["class"]})
TR=realtr*RW+syn+aug
C=sorted(set(r["class"] for r in TR)); ci={c:i for i,c in enumerate(C)}
class M(torch.nn.Module):
    def __init__(s): super().__init__(); s.e=torch.nn.EmbeddingBag(NB,DIM,mode="mean"); s.o=torch.nn.Linear(DIM,len(C))
    def forward(s,i,o): return s.o(s.e(i,o))
def batch(xs):
    fs=[feats(x) for x in xs]; off=[0]
    for f in fs[:-1]: off.append(off[-1]+len(f))
    return torch.tensor(sum(fs,[])),torch.tensor(off)
models=[]
t0=time.time()
for sd in range(SEEDS):
    torch.manual_seed(sd); random.seed(sd); m=M(); opt=torch.optim.Adam(m.parameters(),lr=LR); idx=list(range(len(TR)))
    for ep in range(EP):
        random.shuffle(idx)
        for i in range(0,len(idx),64):
            b=idx[i:i+64]; a,o=batch([join_fields(TR[j]["line"]) for j in b]); l=torch.nn.functional.cross_entropy(m(a,o),label_smoothing=LS,target=torch.tensor([ci[TR[j]["class"]] for j in b])); opt.zero_grad(); l.backward(); opt.step()
    models.append(m.eval())
if G("QUANT",0):
    for m in models:
        W=m.e.weight.data; sc=W.abs().amax(1,keepdim=True).clamp(min=1e-8)/127; q=torch.round(W/sc).clamp(-127,127); m.eq,m.es=q.to(torch.int8),sc[:,0].clone(); m.e.weight.data=q*sc
        W=m.o.weight.data; sc=W.abs().amax(1,keepdim=True)/127; q=torch.round(W/sc); m.oq,m.os_=q.to(torch.int8),sc[:,0].clone(); m.o.weight.data=q*sc
    print("int8 quantized")
params=sum(p.numel() for p in models[0].parameters())
print(f"NB=2^{sys.argv[1]} DIM={DIM} EP={EP} seeds={SEEDS} params/model={params/1e6:.1f}M ({params*4/1e6:.0f}MB fp32, {params/1e6:.0f}MB int8) train {time.time()-t0:.0f}s")
GATE=G("GATE",1); COST=G("COST",2)
def probs(line):
    if is_frame(line) or (GATE and thin(line)) or (GATE and level(line) in ("info","debug")):
        z=torch.zeros(len(C)); z[C.index("unknown")]=1; return z
    a,o=batch([line[:4000]])  # the Go reader keeps 4000 characters
    with torch.no_grad(): return sum(torch.softmax(m(a,o),-1)[0] for m in models)/len(models)
TH=[float(x) for x in os.environ.get("TH","0.95").split(",")]
def ev(name,R,show=False):
    P=[probs(join_fields(r["line"])) for r in R]; out=[]
    for th in TH:
        ok=u=w=0; bad=[]
        for r,p in zip(R,P):
            c=C[int(p.argmax())] if p.max()>=th else "unknown"
            if c==r["class"]: ok+=1
            elif c=="unknown": u+=1
            else: w+=1; bad.append((r["class"],c,round(float(p.max()),2),r["line"][:90]))
        out.append(f"th{th}: exact {100*ok/len(R):.1f}% safe {100*(ok+u)/len(R):.1f}% wrong {w}")
        if show and th==TH[-1]: [print("   ",b) for b in bad]
    print(f"{name} ({len(R)}): "+" | ".join(out))
import itertools
def decide(p,thc,base):
    c=C[int(p.argmax())]; return c if p.max()>=thc.get(c,base) else "unknown"
def score(R,P,thc,base):
    ok=w=0
    for r,p in zip(R,P):
        c=decide(p,thc,base); ok+=c==r["class"]; w+=(c!=r["class"] and c!="unknown")
    return ok,w
base=TH[-1]; PD=[probs(join_fields(r["line"])) for r in dev]; best=None
for a,b in itertools.product([base,0.93,0.95,0.97,0.99],[base,0.93,0.95,0.97,0.99]):
    thc={"connection":a,"program-defect":b}; ok,w=score(dev,PD,thc,base); sc=ok-COST*w
    if best is None or sc>best[0]: best=(sc,thc)
THC=best[1]; print("per-class thresholds from dev:",THC)
def ev2(name,R):
    P=[probs(join_fields(r["line"])) for r in R]; ok,w=score(R,P,THC,base); print(f"{name} ({len(R)}) per-class: exact {100*ok/len(R):.1f}% safe {100*(len(R)-w)/len(R):.1f}% wrong {w}")
ev2("DEV(real)",dev)
for n,R in tests.items(): ev2(n,R)
ev("DEV(real)",dev,"show" in sys.argv)
for n,R in tests.items(): ev(n,R,"show" in sys.argv)

if G("ODD",0):
    odd=["", "   ", "=====", "x"*5000, "connection "*800, "错误: 无法连接到数据库 db:5432", "Fehler: Verbindung zum Server abgelehnt", "خطأ في الاتصال بقاعدة البيانات", "🔥🔥🔥", "\x00\x01\x02", "{}", "{\"level\":\"error\"}", "level=error", "E0301 10:00:00.1 1 x.go:1] ", "null", "0"*300, "a b c d e f g", "Done.", "OK", "exit 1"]
    for x in odd:
        p=probs(x); c=C[int(p.argmax())] if p.max()>=0.95 else "unknown"; print("ODD",c,round(float(p.max()),2),repr(x[:50]))
    t=time.time(); [probs(r["line"]) for r in tests["bigtest.jsonl"]]; print(f"ms/line (3 seeds, python) {(time.time()-t)*1000/1163:.2f}")

if os.environ.get("EXPORT"):
    import hashlib,struct
    assert G("QUANT",0), "export needs QUANT=1"
    b=bytearray(b"KLOGMDL1")+struct.pack("<5I",1,int(sys.argv[1]),DIM,len(C),len(models))
    for c in C: b+=bytes([len(c)])+c.encode()
    b+=b"".join(struct.pack("<f",THC.get(c,base)) for c in C)
    for m in models:
        b+=m.eq.numpy().tobytes()+m.es.numpy().astype("<f4").tobytes()
        b+=m.oq.numpy().tobytes()+m.os_.numpy().astype("<f4").tobytes()+m.o.bias.data.numpy().astype("<f4").tobytes()
    b+=hashlib.sha256(bytes(b)).digest()
    open(os.environ["EXPORT"],"wb").write(b); print("exported",len(b),"bytes",hashlib.sha256(bytes(b)).hexdigest())

if os.environ.get("PARITY"):
    # 2000 lines for the Go parity test: the class probabilities the
    # trained networks give, gates included. Deterministic. The lines
    # are scored as written, as Go's Model.Scores reads them; Classify
    # joins a logfmt line's message fields first (join_fields).
    pr=random.Random(11); pool=[r["line"] for R in tests.values() for r in R]
    pool+=[json.loads(l)["line"] for l in open(f"{D}/fixture-lines.jsonl")]
    odd=["","   ","=====","x"*5000,"connection "*800,"错误: 无法连接到数据库 db:5432","Fehler: Verbindung zum Server abgelehnt","خطأ في الاتصال بقاعدة البيانات","\x00\x01\x02","{}",'{"level":"error"}',"level=error","null","at com.x.Y(Z.java:1)","Traceback (most recent call last):","+ set -x"]
    lines=odd[:]
    while len(lines)<2000:
        base_line=pr.choice(pool); lv=pr.choice(["error","warn","fatal","info","debug"]); v=variants(base_line,pr,lv); lines.append(pr.choice(list(v.values())))
    with open(os.environ["PARITY"],"w") as f:
        for ln in lines:
            p=probs(ln); f.write(json.dumps({"line":ln,"p":{c:round(float(p[i]),6) for i,c in enumerate(C)}},ensure_ascii=False)+"\n")
    print("parity lines",len(lines))
