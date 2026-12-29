import {useEffect, useRef} from 'react';
import {assetUrl} from './assets';

const OFFSETS = [1, -1, 2]; // most likely next photo first

// Loads and decodes the originals around the open photo, so that switching to
// them is instant. Pass an empty list while the viewer is closed.
export const usePreloadedPhotos = (names, index) => {
    const cache = useRef(new Map()); // url -> Image; the reference keeps it in memory

    const count = names.length;
    const urlAt = (i) => assetUrl("origin", names[(i + count) % count]);
    const current = count ? urlAt(index) : "";
    const wanted = count
        ? OFFSETS.map((offset) => urlAt(index + offset))
            .filter((url) => url !== current && /\.(jpe?g|png)(\?|$)/i.test(url))
        : [];
    const wantedKey = wanted.join("\n");

    useEffect(() => {
        const images = cache.current;
        const urls = wantedKey ? wantedKey.split("\n") : [];
        images.forEach((image, url) => {
            if (url === current || urls.includes(url)) return;
            image.src = ""; // cancels a download that is no longer needed
            images.delete(url);
        });
        urls.forEach((url) => {
            if (images.has(url)) return;
            const image = new Image();
            image.src = url;
            image.decode().catch(() => {}); // cancelled or broken: the viewer loads it itself
            images.set(url, image);
        });
    }, [current, wantedKey]);
};
