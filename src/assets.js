// Rotated photos keep their URL, so a version is added to bypass the image cache.
const versions = new Map();

const normalize = (name) => name.replace(/^\/+/, "");

export const assetUrl = (folder, name) => {
    const path = normalize(name);
    const version = versions.get(path);
    const url = `/assets/${folder}/${path.split("/").map(encodeURIComponent).join("/")}`;
    return version ? `${url}?v=${version}` : url;
};

export const markAssetChanged = (name) => versions.set(normalize(name), Date.now());
