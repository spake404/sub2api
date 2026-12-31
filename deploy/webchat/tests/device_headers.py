"""Offline checks for the Open WebUI overlay. Requires the WebUI Python dependencies."""
import sys
import unittest
from pathlib import Path
from types import SimpleNamespace

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'ui/backend/open_webui/routers'))
from webchat_device import guard_callback, scoped_headers
from fastapi import HTTPException


class DeviceHeaders(unittest.IsolatedAsyncioTestCase):
    def test_only_configured_source_gets_device(self):
        user = SimpleNamespace(email='user@example.invalid')
        request = SimpleNamespace(headers={
            'x-webchat-device': 'synthetic',
            'x-sub2-user-email': user.email,
        })
        origin = 'http://sub2api-webchat-bridge:3081'
        for url, expected in [
            (origin + '/v1', True),
            (origin + '/media/v1/models', True),
            ('https://example.invalid/v1', False),
            ('http://sub2api-webchat-bridge.example.invalid:3081', False),
        ]:
            headers = scoped_headers(request, user, url, {'x-webchat-device': 'ignored'})
            self.assertNotIn('x-webchat-device', headers)
            self.assertEqual(headers.get('X-Webchat-Device'), 'synthetic' if expected else None)
        self.assertEqual(scoped_headers(None, None, origin, {}), {})
        request.headers['x-sub2-user-email'] = 'other@example.invalid'
        with self.assertRaises(HTTPException):
            scoped_headers(request, user, origin, {})

    async def test_redirect_does_not_forward_device(self):
        req = SimpleNamespace(url='https://example.invalid/', headers={'X-Webchat-Device': 'synthetic'})
        with self.assertRaises(HTTPException):
            await guard_callback(req, None)


if __name__ == '__main__':
    unittest.main()
