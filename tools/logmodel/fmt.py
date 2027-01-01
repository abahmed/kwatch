import json,random,re
# The quoted message fields of a logfmt line. join_fields gives a line
# whose words are spread over several of them (msg="failed to start"
# error="no such host") one field that holds them all, joined in the
# order a JSON line's keys are. clean() reads only the first quoted
# field, and the Go parity test holds it to the trained model, so the
# Go reader joins the fields before clean, in what Classify reads
# (joinFields in internal/logclass/text.go); this is its port.
QF=re.compile(r'(?:^|\s)(msg|message|error|err)="((?:[^"\\]|\\.)*)"')
def join_fields(s):
    found=list(QF.finditer(s))
    if len(found)<2: return s
    v={}
    for m in found:
        if not v.get(m.group(1)): v[m.group(1)]=m.group(2)
    parts=[v[k] for k in ("msg","message","error","err","exception") if v.get(k)]
    if len(parts)<2: return s
    f=found[0]
    return s[:f.start(2)]+" ".join(parts)+s[f.end(2):]
def variants(line, rnd, lvl="error"):
    K={'info':'I','debug':'I','warn':'W','error':'E','fatal':'F'}[lvl]
    esc=json.dumps(line)[1:-1]
    v={
     "plain": line,
     "json": '{"level":"%s","ts":"2026-03-01T10:00:00.123Z","caller":"app/main.go:%d","msg":"%s","trace_id":"4bf92f3577b34da6"}'%(lvl,rnd.randint(10,300),esc),
     "json2": '{"@timestamp":"2026-03-01T10:00:00Z","log.level":"%s","message":"%s","service.name":"api"}'%(lvl.upper(),esc),
     "logfmt": 'time=2026-03-01T10:00:00Z level=%s msg="%s" pod=api-7d9f req_id=a81f'%(lvl,line.replace('"',"'")),
     "klog": '%s0301 10:00:00.123456       1 controller.go:%d] %s'%(K,rnd.randint(10,400),line),
     "ansi": '\x1b[31m%s\x1b[0m [2026-03-01 10:00:00] %s'%(lvl.upper(),line),
     "upper": line.upper(),
     "prefix": '[api-7d9f8c-x2k4l] 2026/03/01 10:00:00 [main] %s (attempt 3/5)'%line,
    }
    return v
