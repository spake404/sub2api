"""Run in a disposable process with the pinned WebUI Slim dependencies."""
import asyncio
import base64
import os
import secrets
import sys
import tempfile
import unittest
from contextlib import asynccontextmanager, ExitStack
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import AsyncMock, patch

from fastapi import HTTPException
from PIL import Image

root = Path(__file__).resolve().parents[1] / '.work/ui'
sys.path.insert(0, str(root / 'backend'))
sandbox = tempfile.TemporaryDirectory()
os.environ.update(
    DATA_DIR=sandbox.name,
    DATABASE_URL='sqlite:///' + (Path(sandbox.name) / 'test.db').as_posix(),
    WEBUI_SECRET_KEY=secrets.token_hex(32),
    OFFLINE_MODE='true',
    USE_SLIM_DOCKER='true',
    ENABLE_VERSION_UPDATE_CHECK='false',
    DO_NOT_TRACK='1',
    GLOBAL_LOG_LEVEL='ERROR',
)

from open_webui.routers import images
from open_webui.utils.images import connections


class Reply:
    def __init__(self, status, data=None):
        self.status = status
        self.ok = status < 400
        self.data = data

    async def __aenter__(self):
        return self

    async def __aexit__(self, *args):
        pass

    async def json(self, **kwargs):
        return self.data


class EditTests(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        self.user = SimpleNamespace(id='fixture', name='demo', email='demo@example.invalid', role='admin')
        self.request = SimpleNamespace(headers={
            'x-webchat-device': 'fixture-device', 'x-sub2-user-email': self.user.email,
        })
        self.directory = 'http://sub2api-webchat-bridge:3081/media/v1'
        self.model = 'gpt-image-2'
        self.connection = {
            'id': 'sub2api-webchat-image', 'type': 'openai', 'url': self.directory,
            'key': secrets.token_hex(16), 'config': {'capabilities': {'image_edit': True}},
        }
        self.form = images.ReferenceEdit(
            chat_id='chat', message_id='q', response_id=self.id(), refs=['file'],
            prompt='调整色彩', model='sub2api-webchat-image:gpt-image-2', vision='unused',
        )
        self.history = {'currentId': self.id(), 'messages': {
            'q': {'role': 'user', 'content': self.form.prompt, 'files': [{'type': 'image', 'id': 'file'}]},
            self.id(): {'role': 'assistant', 'parentId': 'q', 'done': False},
        }}
        path = Path(sandbox.name) / 'uploads' / 'fixture.png'
        path.parent.mkdir(exist_ok=True)
        Image.new('RGB', (16, 16), 'blue').save(path)
        self.output = base64.b64encode(path.read_bytes()).decode()
        self.checked = self.submitted = 0
        self.check_status, self.edit_status = 204, 200
        self.listed = []
        self.patches = ExitStack()
        self.addCleanup(self.patches.close)
        for obj, name, value in [
            (connections.Config, 'get', [self.connection]),
            (connections.Groups, 'get_groups_by_member_id', []),
            (connections, 'get_session', self),
            (images, 'get_session', self),
            (images, 'get_image_config', SimpleNamespace(ENABLE_IMAGE_EDIT=True, ENABLE_IMAGE_GENERATION=True)),
            (images.Chats, 'get_chat_by_id_and_user_id', SimpleNamespace(chat={'history': self.history})),
            (images.Files, 'get_file_by_id_and_user_id', SimpleNamespace(path=path, meta={})),
            (images, 'upload_image', (None, {'id': 'result'})),
        ]:
            self.patches.enter_context(patch.object(obj, name, AsyncMock(return_value=value)))

        @asynccontextmanager
        async def output(*args):
            yield self.history['messages'][self.id()]

        self.patches.enter_context(patch.object(images.Chats, 'edit_message_output', output))

    def get(self, url, headers, **kwargs):
        self.assertEqual(headers['X-Webchat-Device'], 'fixture-device')
        self.listed.append(url)
        if url == self.directory + '/models':
            return Reply(200, {'data': [{'id': self.model}]})
        self.assertEqual(url, self.directory + '/model/info')
        return Reply(200, {'data': [{
            'model_name': self.model, 'model_info': {'mode': 'image_generation'},
        }]})

    def post(self, url, headers, **kwargs):
        self.assertEqual(headers['X-Webchat-Device'], 'fixture-device')
        self.assertFalse(kwargs['allow_redirects'])
        if url == images._EDIT_URL + '/check':
            self.checked += 1
            return Reply(self.check_status)
        self.assertEqual(url, images._EDIT_URL)
        self.submitted += 1
        return Reply(self.edit_status, {'data': [{'b64_json': self.output}]})

    async def test_preflight_status_and_model_discovery(self):
        self.assertEqual(await images.check_edit_access(self.request, self.user), {'ready': True})
        self.assertEqual(self.listed, [self.directory + '/models', self.directory + '/model/info'])
        for status in [401, 403, 429, 503]:
            self.check_status = status
            with self.assertRaises(HTTPException) as caught:
                await images.check_edit_access(self.request, self.user)
            self.assertEqual(caught.exception.status_code, status)
        self.assertEqual((self.checked, self.submitted), (5, 0))

    async def test_duplicate_and_failed_claim(self):
        self.edit_status = 503
        for expected in [502, 409]:
            with self.assertRaises(HTTPException) as caught:
                await images.chat_edit(self.request, self.form, self.user)
            self.assertEqual(caught.exception.status_code, expected)
        self.assertEqual(self.submitted, 1)

    async def test_concurrent_reply(self):
        results = await asyncio.gather(*[
            images.chat_edit(self.request, self.form, self.user) for _ in range(2)
        ], return_exceptions=True)
        self.assertEqual([v.status_code for v in results if isinstance(v, HTTPException)], [409])
        self.assertEqual(self.submitted, 1)
        self.assertEqual(self.history['messages'][self.id()]['files'][0]['id'], 'result')


if __name__ == '__main__':
    unittest.main()
