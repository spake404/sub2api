"""Device context belongs only to the authenticated internal bridge callback."""
from urllib.parse import urlsplit
from fastapi import HTTPException

def is_bridge(url):
    try:
        target = urlsplit(str(url))
        return target.scheme == "http" and target.netloc == "sub2api-webchat-bridge:3081"
    except ValueError:
        return False

def device_headers(request, user):
    device = request.headers.get("x-webchat-device", "") if request is not None else ""
    if not device or not user or request.headers.get("x-sub2-user-email", "").casefold() != user.email.casefold():
        raise HTTPException(401, "请同步主站登录后重试")
    return {"X-Webchat-Device": device, "X-OpenWebUI-User-Email": user.email}

def scoped_headers(request, user, url, headers):
    result = {k: v for k, v in headers.items() if k.casefold() != "x-webchat-device"}
    if is_bridge(url) and request is not None and user is not None:
        result.update(device_headers(request, user))
    return result

async def guard_callback(request, handler):
    # aiohttp runs middleware on each redirect hop.
    # Edit requests deliberately carry the same binding on the two explicit POST paths.
    # Both call sites set allow_redirects=False. This is not an origin for model discovery.
    direct_edit = getattr(request, 'method', '') == 'POST' and str(request.url) in (
        'http://sub2api-webchat-edit:3082/media/v1/images/edits/check',
        'http://sub2api-webchat-edit:3082/media/v1/images/edits',
    )
    if "X-Webchat-Device" in request.headers and not (is_bridge(request.url) or direct_edit):
        raise HTTPException(503, "内部授权请求不能转发到其他地址")
    return await handler(request)
