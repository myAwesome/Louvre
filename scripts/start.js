// Runs `react-scripts start` without watching public/assets: otherwise every
// rotated photo or updated thumbnail makes the dev server reload the page.
process.env.BABEL_ENV = 'development';
process.env.NODE_ENV = 'development';
require('react-scripts/config/env'); // the dev server config reads .env values on load

const path = require('path');
const { appPublic } = require('react-scripts/config/paths');

const configPath = require.resolve('react-scripts/config/webpackDevServer.config');
const createConfig = require(configPath);
const assetsDir = path.join(appPublic, 'assets');

require.cache[configPath].exports = (...args) => {
  const config = createConfig(...args);
  const { watch } = config.static;
  config.static.watch = { ...watch, ignored: [].concat(watch.ignored, assetsDir) };
  return config;
};

require('react-scripts/scripts/start');
