export const API_BASE = process.env.REACT_APP_API_URL || 'http://localhost:8080';

// Set for the desktop build, where links cannot open a browser tab.
export const IS_DESKTOP = process.env.REACT_APP_DESKTOP === '1';
