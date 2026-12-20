#!/usr/bin/env node
// Folds every superseded ADR into the ADR that finally replaces it, renumbers the rest 1..N and rewrites the
// references, so the decisions read as if they had always been the current ones.
// Without --apply it only prints the plan. The prose of each surviving ADR is rewritten by hand beforehand:
// the script refuses to run while a survivor still cites an ADR of its own chain.
import { execFileSync } from 'node:child_process';
import { readFileSync, readdirSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const root = execFileSync('git', ['rev-parse', '--show-toplevel'], { encoding: 'utf8' }).trim();
const decisionsDir = 'design/architecture/decisions';
const apply = process.argv.includes('--apply');

// Generated files are rebuilt by their own tools; rewriting them would hide that they are stale.
const generated = [
    /(^|\/)node_modules\//,
    /(^|\/)\.features-gen\//,
    /(^|\/)playwright-report\//,
    /(^|\/)reports\//,
    /^design\/architecture\/workspace\.html$/,
    /^design\/architecture\/workspace\.drift\.(json|md)$/,
];

const fail = (lines) => {
    console.error(lines.join('\n'));
    process.exit(1);
};

function readAdrs() {
    return readdirSync(join(root, decisionsDir))
        .filter((f) => /^\d{4}-.+\.md$/.test(f))
        .sort()
        .map((file) => {
            const text = readFileSync(join(root, decisionsDir, file), 'utf8');
            const field = (key) => text.match(new RegExp(`^${key}:\\s*"?([^"\\n]*)"?\\s*$`, 'm'))?.[1].trim();
            const by = field('superseded-by');
            return {
                file,
                num: Number(file.slice(0, 4)),
                slug: file.slice(5),
                status: field('status'),
                supersededBy: by && by !== 'null' ? Number(by) : null,
            };
        });
}

function buildPlan(adrs) {
    const byNum = new Map(adrs.map((a) => [a.num, a]));
    const errors = [];
    const survivorOf = (adr) => {
        const seen = new Set();
        let current = adr;
        while (current.supersededBy !== null) {
            if (seen.has(current.num)) return errors.push(`Cycle de remplacement autour de ${adr.file}`), null;
            seen.add(current.num);
            const next = byNum.get(current.supersededBy);
            if (!next) return errors.push(`${current.file} : superseded-by "${current.supersededBy}" introuvable`), null;
            current = next;
        }
        return current;
    };

    const chains = new Map();
    for (const adr of adrs) {
        if (adr.status === 'superseded' && adr.supersededBy === null) errors.push(`${adr.file} : superseded sans superseded-by`);
        const survivor = survivorOf(adr);
        if (!survivor) continue;
        if (!chains.has(survivor.num)) chains.set(survivor.num, { survivor, members: [] });
        chains.get(survivor.num).members.push(adr);
    }
    if (errors.length) fail(errors);

    // A merged decision takes the place of the oldest ADR of its chain: it reads as the original one.
    const ordered = [...chains.values()].sort(
        (a, b) => Math.min(...a.members.map((m) => m.num)) - Math.min(...b.members.map((m) => m.num)),
    );
    const numMap = new Map();
    const fileMap = new Map();
    ordered.forEach((chain, index) => {
        const num = index + 1;
        chain.newNum = num;
        chain.newFile = `${String(num).padStart(4, '0')}-${chain.survivor.slug}`;
        for (const m of chain.members) {
            numMap.set(m.num, num);
            fileMap.set(m.file, chain.newFile);
        }
    });
    return { chains: ordered, numMap, fileMap };
}

function trackedTextFiles() {
    return execFileSync('git', ['ls-files', '-z'], { cwd: root, encoding: 'utf8' })
        .split('\0')
        .filter((f) => f && !generated.some((re) => re.test(f)))
        .filter((f) => {
            try {
                return !readFileSync(join(root, f)).includes(0);
            } catch {
                return false;
            }
        });
}

// A bare "ADR n" is only trusted where every ADR is a local one: other files also cite foreign ADR corpora.
const trustsBareRefs = (file) => file.startsWith(`${decisionsDir}/`) || file === 'design/architecture/README.md';

function rewrite(file, text, { numMap, fileMap }, review) {
    const mapNum = (n) => numMap.get(Number(n)) ?? Number(n);
    const mapList = (nums) => [...new Set(nums.map(mapNum))];
    const fileNames = [...fileMap.keys()].map((f) => f.replace(/[.-]/g, '\\$&')).join('|');
    const bareAllowed = trustsBareRefs(file);
    const isFeature = file.endsWith('.feature');

    const pattern = new RegExp(
        [
            `\\[ADR (\\d+)\\]\\(([^)\\s]*?)(${fileNames})\\)`, // [ADR n](…/NNNN-slug.md)
            `(${fileNames})`, // NNNN-slug.md alone
            `(?<!\\[)\\bADR (\\d+)((?:(?:, | et )\\d+)*)\\b`, // ADR n, m et p
            '@ADR-(\\d+)\\b',
        ].join('|'),
        'g',
    );
    let out = text.replace(pattern, (match, linkNum, linkPath, linkFile, aloneFile, bareNum, bareRest, tagNum, offset) => {
        if (linkFile) return `[ADR ${mapNum(linkNum)}](${linkPath}${fileMap.get(linkFile)})`;
        if (aloneFile) return fileMap.get(aloneFile);
        if (bareNum) {
            const nums = [bareNum, ...(bareRest.match(/\d+/g) ?? [])];
            if (!bareAllowed) {
                if (nums.some((n) => !numMap.has(Number(n)) || mapNum(n) !== Number(n))) {
                    const line = text.slice(0, offset).split('\n').length;
                    review.push(`${file}:${line} : « ${match} » (${nums.map((n) => (numMap.has(Number(n)) ? `${n}→${mapNum(n)}` : `${n} inconnu`)).join(', ')})`);
                }
                return match;
            }
            const mapped = mapList(nums);
            if (mapped.length < nums.length) return `ADR ${mapped.join(', ')}`;
            return match.replace(/\d+/g, (n) => String(mapNum(n)));
        }
        if (tagNum) return isFeature ? `@ADR-${mapNum(tagNum)}` : match;
        return match;
    });

    if (isFeature) {
        // Two tags can now name the same merged ADR.
        out = out.replace(/^([ \t]*)(@\S+(?:[ \t]+@\S+)*)[ \t]*$/gm, (_, indent, tags) => indent + [...new Set(tags.split(/\s+/))].join(' '));
    }
    if (/^design\/epics\/[^/]+\/_[^/]+\.spec\.md$/.test(file)) {
        out = out.replace(/^adr:\s*\[([^\]]*)\]/m, (_, list) => {
            const nums = mapList(list.split(',').map((s) => s.trim()).filter(Boolean)).sort((a, b) => a - b);
            return `adr: [${nums.join(', ')}]`;
        });
    }
    return out;
}

function checkSurvivors(chains) {
    const errors = [];
    for (const { survivor, members } of chains) {
        if (members.length < 2) continue;
        const text = readFileSync(join(root, decisionsDir, survivor.file), 'utf8').replace(/^---\n[\s\S]*?\n---\n/, '');
        for (const m of members.filter((x) => x !== survivor)) {
            const cites = new RegExp(`${m.file.replace(/[.-]/g, '\\$&')}|\\bADR ${m.num}\\b|ADR-${m.num}\\b`);
            if (cites.test(text)) errors.push(`${survivor.file} cite encore ${m.file} : réécrire son texte d'abord`);
        }
    }
    if (errors.length) fail(errors);
}

const adrs = readAdrs();
const plan = buildPlan(adrs);
const changed = plan.chains.filter((c) => c.members.length > 1 || c.newFile !== c.survivor.file);
if (!changed.length) {
    console.log('Rien à compacter : aucun ADR remplacé, numérotation continue.');
    process.exit(0);
}

console.log('Plan :');
for (const c of plan.chains) {
    const from = c.members.map((m) => m.file).join(' + ');
    console.log(`  ${from === c.newFile ? '=' : '→'} ${c.newFile}${from === c.newFile ? '' : `  ⟵ ${from}`}`);
}
if (!apply) {
    console.log('\nAucun fichier modifié. Relancer avec --apply une fois le texte des ADR fusionnés réécrit.');
    process.exit(0);
}

checkSurvivors(plan.chains);

const review = [];
for (const file of trackedTextFiles()) {
    const path = join(root, file);
    const text = readFileSync(path, 'utf8');
    const out = rewrite(file, text, plan, review);
    if (out !== text) writeFileSync(path, out);
}

// Rename through temporary names: the mapping is a permutation, a direct rename could overwrite a file.
const dir = join(root, decisionsDir);
for (const c of plan.chains) {
    for (const m of c.members.filter((x) => x !== c.survivor)) rmSync(join(dir, m.file));
    renameSync(join(dir, c.survivor.file), join(dir, `.tmp-${c.newFile}`));
}
for (const c of plan.chains) {
    const target = join(dir, c.newFile);
    renameSync(join(dir, `.tmp-${c.newFile}`), target);
    const text = readFileSync(target, 'utf8')
        .replace(/^supersedes:.*$/m, 'supersedes: null')
        .replace(/^superseded-by:.*$/m, 'superseded-by: null')
        .replace(/^# \d+\./m, `# ${String(c.newNum).padStart(4, '0')}.`);
    writeFileSync(target, text);
}

console.log(`\n${plan.chains.length} ADR, numérotés de 1 à ${plan.chains.length}.`);
if (review.length) {
    console.log('\nRéférences nues hors decisions/ et design/architecture/README.md, laissées telles quelles (à vérifier) :');
    for (const line of review) console.log(`  ${line}`);
}
console.log(`\nÀ régénérer : workspace.html (c4-design), workspace.drift.* (c4-drift), .features-gen (tests e2e).`);
