import React from 'react';
import {assetUrl} from '../assets';

const FOLDER = "300"

// Fills its parent. `loading` must come before `src`, otherwise some browsers
// start the request before they know that it should be lazy.
const Thumb = ({ name }) => (
    <img className="thumb-img" loading="lazy" decoding="async" src={assetUrl(FOLDER, name)} alt="" />
);

export default Thumb;
