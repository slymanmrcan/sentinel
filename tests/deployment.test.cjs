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

test('the dashboard runs without host PID sharing, root or Docker group membership', () => {
    const compose = fs.readFileSync(path.join(__dirname, '../docker-compose.yml'), 'utf8').split('\n');
    const service = block(compose, 'sentinel:', 2).join('\n');
    const image = fs.readFileSync(path.join(__dirname, '../Dockerfile'), 'utf8');
    assert.match(image, /^USER 65532:65532$/m);
    assert.match(service, /user: "65532:65532"/);
    assert.match(service, /JOURNAL_GID:-65532/);
    assert.match(service, /- DOCKER_SOCKET=disabled$/m);
    assert.match(service, /- CONTAINER_API_URL$/m);
    assert.match(service, /source: \.\/data\s+target: \/data\s+bind:\s+create_host_path: false/);
    assert.doesNotMatch(service, /^    (pid|privileged|cap_add):|docker\.sock|DOCKER_GID/m);
    assert.doesNotMatch(service, /- \/run\//);
    assert.match(service, /read_only: true/);
    assert.match(service, /no-new-privileges:true/);
    assert.match(service, /cap_drop:\s+- ALL/);
    assert.match(service, /\/proc:\/host\/proc:ro/);
    assert.match(service, /\/sys:\/host\/sys:ro/);
});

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
