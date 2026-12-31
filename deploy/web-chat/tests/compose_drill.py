"""Offline config rendering only. Pass a standalone Compose v2 executable or use docker compose."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parents[1]
compose = sys.argv[1:] or ['docker', 'compose']
legacy = root / 'compose.legacy.yml'
unified = root / 'compose.unified.yml'
base = root.parent / 'docker-compose.yml'


def test(files, *routes, volume='old', fail=False, **options):
    args = [*compose, '--env-file', str(empty), '-p', 'fixture']
    for file in files:
        args.extend(['-f', str(file)])
    config = subprocess.check_output([*args, 'config', '--format', 'json'], env={**env, **options})
    args = [sys.executable, str(root / 'check_mode.py'), '--legacy-volume', volume]
    for route in routes:
        args.extend(['--route', route])
    result = subprocess.run(args, input=config)
    if result.returncode != int(fail):
        raise RuntimeError('unexpected validation result')


with tempfile.TemporaryDirectory() as tmp:
    empty = Path(tmp) / 'empty'
    empty.touch()
    env = {k: v for k, v in os.environ.items() if k.upper() in
           ('PATH', 'SYSTEMROOT', 'TEMP', 'TMP', 'HOME', 'USERPROFILE', 'APPDATA', 'LOCALAPPDATA')}
    env.update(WEB_CHAT_MAIN_IMAGE='main:fixture', WEB_CHAT_UI_IMAGE='ui:fixture',
               WEB_CHAT_PROVIDER_PATH=str(empty), POSTGRES_PASSWORD='fixture')
    old = Path(tmp) / 'old.yml'
    old.write_text("""services:
  sub2api-openwebui:
    image: ui:fixture
    volumes: [old:/app/backend/data]
  sub2api-webchat-bridge:
    image: original:fixture
    expose: ["3081"]
  sub2api-webchat-edit:
    image: edit:fixture
    expose: ["3082"]
volumes:
  old:
    name: old
""")
    test([base, old, root.parent / 'webchat/compose.override.yml', legacy], 'legacy')
    test([base, unified], 'unified')
    test([base, unified], 'unified', WEB_CHAT_KEY_MODE='auto', WEB_CHAT_HISTORY_SCOPE='user',
         WEB_CHAT_MEDIA_ENABLED='true', WEB_CHAT_EXTENDED_SYNC='true', WEB_CHAT_REMEMBER_GROUP='true')
    test([base, unified], 'unified', WEB_CHAT_KEY_MODE='hybrid')
    test([base, unified], 'unified', WEB_CHAT_KEY_MODE='invalid', fail=True)
    test([base, unified], 'legacy', fail=True)
    test([base, unified], 'legacy', 'unified', fail=True)
    test([base, legacy, unified], 'unified', fail=True)
    test([base, unified, legacy], 'legacy', fail=True)
    test([base, unified], 'unified', volume='fixture_web-chat', fail=True)
    print('PASS 4 valid configurations and 6 expected rejections')
