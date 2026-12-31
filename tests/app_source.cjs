'use strict';
// Ricompone i pezzi di src/pubcraftgui/web/static/app/*.js in ordine di nome,
// senza separatori: è il sorgente che il server serve su /static/app.js.
const fs = require('node:fs');
const path = require('node:path');

const dir = path.join(__dirname, '../src/pubcraftgui/web/static/app');
const files = fs.readdirSync(dir).filter(name => name.endsWith('.js')).sort();
if (files.length === 0) throw new Error(`no app source pieces in ${dir}`);
module.exports = files.map(name => fs.readFileSync(path.join(dir, name), 'utf8')).join('');
