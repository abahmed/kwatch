import json,random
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
