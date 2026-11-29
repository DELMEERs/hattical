"""Opt-in live Linux smoke test. Uses private temporary DBs; prints counts only.
Build ./hat first. Run from the repository root: python3 scripts/smoke.py
"""
import json
import pathlib
import subprocess
import tempfile

with tempfile.TemporaryDirectory(prefix='hattical-smoke-') as directory:
 root=pathlib.Path(directory)
 def run(db,*args):
  result=subprocess.run(['./hat','--db',str(db),'--json',*args],capture_output=True,text=True,timeout=60)
  if result.returncode:
   raise RuntimeError(f'command {args[0]} failed with code {result.returncode}; diagnostics omitted to keep host metadata private')
  return json.loads(result.stdout),len(result.stderr.splitlines())
 db=root/'a.db'
 scan,diagnostics=run(db,'scan','hybrid','--project','.','--timeout','30s')
 print(json.dumps({'complete':scan['complete'],'nodes':scan['nodes'],'edges':scan['edges'],'diagnostic_lines':diagnostics}))
 snapshot,_=run(db,'snapshot','show',scan['snapshot_id'])
 if not snapshot['graph']['nodes']: raise AssertionError('empty graph')
 edges=snapshot['graph']['edges']
 if edges:
  edge=edges[0]
  explanation,_=run(db,'explain',edge['source'],edge['target'])
  if not explanation['evidence']: raise AssertionError('missing proof')
  walk,_=run(db,'xray',edge['source'])
  if not walk['nodes']: raise AssertionError('empty X-Ray')
 exported,_=run(db,'export')
 file=root/'export.json';file.write_text(json.dumps(exported))
 run(root/'b.db','import',str(file))
 restored,_=run(root/'b.db','export')
 if restored!=exported: raise AssertionError('round-trip mismatch')
 print('hybrid -> SQLite -> X-Ray -> Explain -> export -> import -> equality: PASS')
