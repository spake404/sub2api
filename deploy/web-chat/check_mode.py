"""Check rendered Compose JSON on stdin against the audited /chat/ route inventory."""
import argparse
import json
import sys


def require(ok, reason):
    if not ok:
        sys.exit(reason)


def validate(config, routes, legacy_volume):
    main = config['services']['sub2api']
    labels = main['labels']
    modes = [key for key in ('legacy', 'unified') if labels.get('webchat.' + key) == 'true']
    require(len(modes) == 1 and modes == routes, 'expected one matching /chat/ route and overlay')
    env = main['environment']
    unified = modes == ['unified']
    require(env['WEB_CHAT_ENABLED'] == str(unified).lower(), 'WEB_CHAT_ENABLED conflict')
    require(legacy_volume.strip(), 'supply the actual legacy volume name')
    if not unified:
        services = config['services']
        if 'sub2api-openwebui' in services:
            mounts = services['sub2api-openwebui']['volumes']
            require({'sub2api-webchat-bridge', 'sub2api-webchat-edit'} <= services.keys(),
                    'missing legacy bridge')
            require(sum(m['target'].endswith('.py') and m.get('read_only', False) for m in mounts) == 6,
                    'expected six read-only Python mounts')
            require(any(m['target'] == '/app/backend/data' and m['type'] == 'volume' and
                        config['volumes'][m['source']]['name'] == legacy_volume for m in mounts),
                    'unexpected legacy data volume')
        require('web-chat' not in config['services'], 'remove unified service from legacy project')
        return
    require(env['WEB_CHAT_OPEN_WEBUI_ORIGIN'] == 'http://web-chat:8080' and
            'web-chat-private' in main['networks'], 'wrong WebUI endpoint')
    require(env['WEB_CHAT_KEY_MODE'] in ('auto', 'manual', 'hybrid') and
            env['WEB_CHAT_HISTORY_SCOPE'] in ('user', 'key'), 'invalid mode')
    for key in ('WEB_CHAT_MEDIA_ENABLED', 'WEB_CHAT_EXTENDED_SYNC', 'WEB_CHAT_REMEMBER_GROUP'):
        require(env[key] in ('true', 'false'), 'invalid boolean')
    ui = config['services']['web-chat']
    require(not ui.get('ports') and not ui.get('network_mode') and
            set(ui['networks']) == {'web-chat-private'} and config['networks']['web-chat-private']['internal'],
            'private network required')
    require(len(ui['volumes']) == 1, 'unexpected mount')
    data = ui['volumes'][0]
    volume = config['volumes']['web-chat']
    require(data['type'] == 'volume' and data['source'] == 'web-chat' and data['target'] == '/app/backend/data'
            and not volume.get('driver_opts') and volume['name'] != legacy_volume, 'data volume conflict')
    for key in ('WEB_CHAT_MEDIA_ENABLED', 'ENABLE_IMAGE_EDIT', 'ENABLE_IMAGE_GENERATION'):
        require(ui['environment'][key] == env['WEB_CHAT_MEDIA_ENABLED'], 'media switch mismatch')
    for key in ('BYPASS_ADMIN_ACCESS_CONTROL', 'ENABLE_ADMIN_WORKSPACE_CONTENT_ACCESS',
                'ENABLE_ADMIN_CHAT_ACCESS', 'ENABLE_ADMIN_EXPORT', 'ENABLE_ADMIN_ANALYTICS',
                'ENABLE_TITLE_GENERATION', 'ENABLE_TAGS_GENERATION', 'ENABLE_FOLLOW_UP_GENERATION',
                'ENABLE_AUTOCOMPLETE_GENERATION', 'ENABLE_SEARCH_QUERY_GENERATION',
                'ENABLE_RETRIEVAL_QUERY_GENERATION', 'ENABLE_IMAGE_PROMPT_GENERATION', 'ENABLE_VIDEO_GENERATION'):
        require(ui['environment'][key] == 'false', 'unsafe setting: ' + key)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--route', choices=['legacy', 'unified'], action='append', required=True)
    parser.add_argument('--legacy-volume', required=True)
    args = parser.parse_args()
    try:
        validate(json.load(sys.stdin), args.route, args.legacy_volume)
    except (ValueError, KeyError, TypeError, AttributeError, IndexError):
        sys.exit('invalid or incomplete Compose JSON')
    print('PASS /chat/ ' + args.route[0])
