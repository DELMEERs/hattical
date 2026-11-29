"""Optional external contract QA: python -m pip install jsonschema, then run this."""
import json
from pathlib import Path
from jsonschema import Draft202012Validator, FormatChecker
schema=json.loads(Path('api/schemas/snapshot.schema.json').read_text())
Draft202012Validator.check_schema(schema)
validator=Draft202012Validator(schema,format_checker=FormatChecker())
validator.validate(json.loads(Path('examples/synthetic.json').read_text()))
print('JSON Schema and synthetic snapshot: PASS')
