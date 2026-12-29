import React, {useEffect, useState} from 'react';
import 'bootstrap/dist/css/bootstrap.min.css';
import {assetUrl} from '../assets';

const API_BASE = process.env.REACT_APP_API_URL || 'http://localhost:8080';
const FOLDER = "300"

const formatSize = (bytes) => `${(bytes / 1024 / 1024).toFixed(1)} MB`;
const getMarks = (item) => ["like", "gp", "nomad", "book"].filter((mark) => item[mark]);

const Duplicates = () => {
    const [groups, setGroups] = useState([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState("");

    useEffect(() => {
        fetch(`${API_BASE}/duplicates`)
            .then((response) => {
                if (!response.ok) throw new Error(`Error: ${response.status}`);
                return response.json();
            })
            .then((json) => setGroups(Array.isArray(json) ? json : []))
            .catch((err) => {
                console.error('Помилка при завантаженні дублікатів:', err);
                setError(err.message);
            })
            .finally(() => setLoading(false));
    }, []);

    const handleDelete = async (name) => {
        try {
            const response = await fetch(`${API_BASE}/actions?name=${encodeURIComponent(name)}&action=del`, { method: "POST" });
            if (!response.ok) throw new Error(`Error: ${response.statusText}`);

            const updated = await response.json();
            setGroups((prev) => prev.map((group) => ({
                ...group,
                items: group.items.map((item) => (item.name === name ? updated : item)),
            })));
        } catch (err) {
            console.error("Action failed:", err.message);
        }
    };

    if (loading) return <p style={{padding: 20}}>Завантаження...</p>;
    if (error) return <p style={{padding: 20}}>Не вдалося завантажити дублікати: {error}</p>;

    return (
        <div className="gallery-wrap">
            <h4 className="items-count"><b>{groups.length}</b> duplicate groups</h4>
            {groups.map((group) => {
                const keptCount = group.items.filter((item) => !item.delete).length;
                return (
                    <div key={`${group.name}-${group.size}`} className="duplicate-group">
                        <h6>{group.name} · {formatSize(group.size)}</h6>
                        <div className="gallery-grid">
                            {group.items.map((item) => (
                                <div key={item.name} className="gallery-card">
                                    <a href={assetUrl("origin", item.name)} target="_blank" rel="noreferrer" title="Open original">
                                        <div
                                            className="gallery-thumb"
                                            style={{ backgroundImage: `url("${assetUrl(FOLDER, item.name)}")` }}
                                        >
                                            <span className="gallery-thumb-rank">{item.rank || 0}</span>
                                        </div>
                                    </a>
                                    <div className="duplicate-path">{item.name}</div>
                                    <div className="card-actions">
                                        {getMarks(item).map((mark) => (
                                            <span key={mark} className="badge text-bg-info">{mark}</span>
                                        ))}
                                        {/* The last remaining copy must not be deletable. */}
                                        <button
                                            className={`btn btn-sm ${item.delete ? "btn-danger" : "btn-outline-secondary"}`}
                                            disabled={!item.delete && keptCount <= 1}
                                            onClick={() => handleDelete(item.name)}>
                                            Del
                                        </button>
                                    </div>
                                </div>
                            ))}
                        </div>
                    </div>
                );
            })}
        </div>
    );
};

export default Duplicates;
