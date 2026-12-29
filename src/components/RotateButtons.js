import React, {useState} from 'react';
import {markAssetChanged} from '../assets';

const API_BASE = process.env.REACT_APP_API_URL || 'http://localhost:8080';

const RotateButtons = ({ name, onRotated }) => {
    const [rotating, setRotating] = useState(false);

    if (!/\.jpe?g$/i.test(name)) return null;

    const handleRotate = async (direction) => {
        setRotating(true);
        try {
            const response = await fetch(`${API_BASE}/rotate?name=${encodeURIComponent(name)}&direction=${direction}`, { method: "POST" });
            if (!response.ok) {
                const body = await response.json().catch(() => ({}));
                throw new Error(body.error || response.statusText);
            }
            markAssetChanged(name);
            onRotated();
        } catch (error) {
            console.error("Rotate failed:", error.message);
        } finally {
            setRotating(false);
        }
    };

    return (
        <>
            <button
                className="btn btn-sm btn-outline-secondary"
                title="Rotate left"
                aria-label="Rotate left"
                disabled={rotating}
                onClick={() => handleRotate("left")}>
                ↺
            </button>
            <button
                className="btn btn-sm btn-outline-secondary"
                title="Rotate right"
                aria-label="Rotate right"
                disabled={rotating}
                onClick={() => handleRotate("right")}>
                ↻
            </button>
        </>
    );
};

export default RotateButtons;
