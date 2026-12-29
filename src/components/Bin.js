import React, {useEffect, useState} from 'react';
import 'bootstrap/dist/css/bootstrap.min.css';
import Button from 'react-bootstrap/Button';
import Modal from 'react-bootstrap/Modal';
import {API_BASE} from '../api';
import Thumb from './Thumb';

const Bin = () => {
    const [data, setData] = useState([]);
    const [loading, setLoading] = useState(true);
    const [errors, setErrors] = useState([]);
    const [confirming, setConfirming] = useState(false);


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
        setConfirming(false);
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
        <div className="gallery-wrap">
            <div>
                <h4><b>{data.length}</b> Trash Bin</h4>
                <button className=" btn btn-danger" disabled={data.length === 0} onClick={() => setConfirming(true)}>Empty All</button>
                {/* Not window.confirm: the desktop app does not support it. */}
                <Modal show={confirming} onHide={() => setConfirming(false)} centered>
                    <Modal.Body>Перемістити в Кошик macOS фото: <b>{data.length}</b>?</Modal.Body>
                    <Modal.Footer>
                        <Button variant="secondary" onClick={() => setConfirming(false)}>Скасувати</Button>
                        <Button variant="danger" onClick={handleEmptyAll}>Перемістити</Button>
                    </Modal.Footer>
                </Modal>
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
                    gridTemplateColumns: "repeat(auto-fit, 300px)",
                    gap: 40,
                    justifyContent: "center",
                    maxWidth: 1250,
                    margin: "auto"
                }}>
                    {data.map((img) => (
                        img.is_dir ? "" : (
                            <div key={img.id} style={{
                                width: "300px",
                                height: "300px",
                                cursor: "pointer",
                                backgroundColor: img.name.slice(-3) !== "jpg" ? "red" : "transparent"
                            }}>
                                <Thumb name={img.name} />
                            </div>
                        )
                    ))}
                </div>
            </div>
        </div>
    );
};

export default Bin;
