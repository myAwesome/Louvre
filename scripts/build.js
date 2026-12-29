// Runs `react-scripts build` without copying public/assets: the photos would
// otherwise be duplicated into the build folder.
process.env.BABEL_ENV = 'production';
process.env.NODE_ENV = 'production';
require('react-scripts/config/env');

const path = require('path');
const fs = require(require.resolve('fs-extra', { paths: [require.resolve('react-scripts/package.json')] }));
const { appPublic } = require('react-scripts/config/paths');

const assetsDir = path.join(appPublic, 'assets');
const copySync = fs.copySync;

fs.copySync = (from, to, options) => copySync(from, to, {
  ...options,
  filter: (file, dest) => file !== assetsDir && options.filter(file, dest),
});

require('react-scripts/scripts/build');
