// Only a follow-up referring to the previous answer may inherit an image.
export function referenceImages(history, id: string, prompt: string, retryId?: string | null) {
	const images = (m) => (m.files ?? []).filter((f) => f.type === 'image' ||
		(f.content_type ?? f.file?.meta?.content_type ?? '').startsWith('image/') ||
		/\.(png|jpe?g|webp|gif|bmp|avif|heic)$/i.test(f.name ?? ''));
	const current = history.messages[id];
	const own = images(current);
	const edit = /修正|更正|改掉|改成蓝色|修改|改成|改为|改一下|换成|调整|继续|再来|背景换|改小|改大|变成|改下|添上|不对|错了|重新绘制|补充|修复|重画|重绘|上图|上一张|刚才|这张|原图|按图|如图|参考图|图中|图片里|图片上|这道题|这题|再加|加上|把.{0,30}(改|换|去掉)|去掉|移除|放大|缩小|补上|标注|\b(edit|modify|previous|this image|change|remove|redraw|resize)\b/i.test(prompt);
	let refs = own;
	if (!own.length && (edit || retryId)) {
		if (retryId) {
			const sibling = history.messages[retryId];
			if (sibling?.parentId !== id) throw new Error('原回复不属于本轮');
			refs = images(sibling);
		}
		let node = current;
		if (!refs.length) for (let depth = 0; depth < 8; depth++) {
			const prior = history.messages[node.parentId];
			const source = prior && history.messages[prior.parentId];
			if (prior?.role !== 'assistant' || source?.role !== 'user') break;
			if (!refs.length) refs = images(prior);
			const originals = images(source);
			if (originals.length) {
				refs = [...refs, ...originals];
				break;
			}
			if (!prior.files?.[0]?.reference_edit) break;
			node = source;
		}
		if (!refs.length && /上图|上一张|这张图|原图|按图|如图|参考图|图中|图片里|图片上|刚才的图|this image/i.test(prompt))
			throw new Error('当前分支没有可用的参考图，请重新上传');
	}
	if (!refs.length && current.files?.length) throw new Error('未找到可编辑的图片，请上传 PNG、JPEG 或 WebP');
	if (!refs.length) return [];
	if (refs.length > 4) throw new Error('每次最多使用四张参考图');
	if (refs.some(f => !f.id && !f.file?.id || f.error || (f.status && f.status !== 'uploaded')))
		throw new Error('图片尚未上传成功，请重新上传');
	return [...new Set(refs.map(f => f.id || f.file.id))];
}
