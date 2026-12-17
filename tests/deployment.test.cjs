const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

// Returns the lines nested under `header` at the given indent, without the header.
function block(lines, header, indent) {
    const start = lines.findIndex((line) => line === ' '.repeat(indent) + header);
    assert.notEqual(start, -1, `${header} not found`);
    const body = [];
    for (const line of lines.slice(start + 1)) {
        const depth = line.length - line.trimStart().length;
        if (line.trim() !== '' && depth <= indent) break;
        body.push(line);
    }
    return body;
}

function sizeInBytes(value) {
    const match = /^(\d+)([kmg])$/.exec(value);
    assert.ok(match, `unexpected size ${value}`);
    return Number(match[1]) * { k: 1024, m: 1024 ** 2, g: 1024 ** 3 }[match[2]];
}

test('compose caps the sentinel container log so request logs cannot fill the disk', () => {
    const compose = fs.readFileSync(path.join(__dirname, '../docker-compose.yml'), 'utf8').split('\n');
    const logging = block(block(compose, 'sentinel:', 2), 'logging:', 4);
    const option = (name) => {
        const line = logging.find((item) => item.trim().startsWith(`${name}:`));
        assert.ok(line, `logging ${name} is not set`);
        return line.split(':').slice(1).join(':').trim().replace(/^["']|["']$/g, '');
    };
    assert.equal(option('driver'), 'json-file');
    const files = Number(option('max-file'));
    assert.ok(Number.isInteger(files) && files >= 2, 'rotation needs at least two files');
    assert.ok(sizeInBytes(option('max-size')) * files <= 100 * 1024 ** 2, 'log cap exceeds 100 MiB');
});
