import React, {useEffect, useState} from 'react';
import 'bootstrap/dist/css/bootstrap.min.css';
import {assetUrl} from '../assets';

const FOLDER = "300"

const Bin = () => {
    const API_BASE = process.env.REACT_APP_API_URL || 'http://localhost:8080';
    const [data, setData] = useState([]);
    const [loading, setLoading] = useState(true);
    const [errors, setErrors] = useState([]);


    useEffect(() => {
         fetchTrashBin()
    }, []);

    const fetchTrashBin = async ()=> {
        fetch(`${API_BASE}/trash-bin`)
            .then((response) => response.json())
            .then((json) => {
                setData(Array.isArray(json) ? json : []);
                setLoading(false);
            })
            .catch((error) => {
                setData([]);
                console.error('Помилка при завантаженні folders даних:', error);
                setLoading(false);
            });
    }

    const handleEmptyAll = async () => {
        if (!window.confirm(`Перемістити в Кошик macOS фото: ${data.length}?`)) return;

        setErrors([]);
        setLoading(true);
        try {
            const response = await fetch(`${API_BASE}/empty`, {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ ids: data.map((item) => item.id) }),
            });
            const result = await response.json().catch(() => ({}));
            if (!response.ok) throw new Error(result.error || response.statusText);
            setErrors(result.errors || []);
        } catch (error) {
            console.error("Action failed:", error.message);
            setErrors([error.message]);
        }
        fetchTrashBin();
    }


    if (loading) {
        return <p>Завантаження...</p>;
    }
    return (
        <div>
            <div>
                <h4><b>{data.length}</b> Trash Bin</h4>
                <button className=" btn btn-danger" disabled={data.length === 0} onClick={()=>handleEmptyAll()}>Empty All</button>
                {errors.length > 0 && (
                    <div className="alert alert-danger mt-3" role="alert">
                        Не вдалося видалити:
                        <ul className="mb-0">
                            {errors.map((message) => <li key={message}>{message}</li>)}
                        </ul>
                    </div>
                )}
                <div style={{
                    display: "grid",
                    gridTemplateColumns: "repeat(4, 1fr)",
                    gap: 40,
                    justifyItems: "center",
                    maxWidth: 1250,
                    margin: "auto"
                }}>
                    {data.map((img, index) => (
                        img.is_dir ? "" : (
                            <div key={index} style={{
                                width: "300px",
                                height: "300px",
                                cursor: "pointer",
                                backgroundColor: img.name.slice(-3) !== "jpg" ? "red" : "transparent"
                            }}>
                                <div style={{
                                         backgroundImage: `url("${assetUrl(FOLDER, img.name)}")`,
                                         width: "100%",
                                         height: "100%",
                                         backgroundSize: "cover"
                                     }}/>
                            </div>
                        )
                    ))}
                </div>
            </div>
        </div>
    );
};

export default Bin;
