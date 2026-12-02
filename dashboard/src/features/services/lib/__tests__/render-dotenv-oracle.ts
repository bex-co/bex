/**
 * Render's own editor parser and formatter, copied from its dashboard chunk
 * `evcommon-BwBiWP9Y.js` as served on 2026-12-01, so the tests can check
 * bex's port against the original on generated input (w4/m739). Only type
 * annotations, the `isFile` field and one unused parameter's name changed.
 * Test-only: nothing in the app imports this file.
 */
/* eslint-disable */
// prettier-ignore
const T=/(?:^|^)\s*(?:(?:export|set)\s+)?([^\s=#][^\s=]*)(?:\s*=\s*?|:\s+?)(\s*'(?:\\'|[^'])*'|\s*"(?:\\"|[^"])*"|\s*`(?:\\`|[^`])*`|[^#\r\n]+)?\s*(?:#.*)?(?:$|$)/gm,E=/^(['"`])([\s\S]*)\1$/gm,D:Record<string,string>={n:`
`,r:`\r`,'"':`"`,"\\":`\\`};
// prettier-ignore
export function renderParse(e:string):{key:string;value:string}[]{let t:{key:string;value:string}[]=[],n=e.replace(/\r\n?/gm,`
`),r:RegExpExecArray|null=null;for(;(r=T.exec(n))!==null;){let[,e,n=``]=r,i=n.trim(),a=i[0];i=i.replace(E,`$2`),a===`"`&&(i=i.replace(/\\(n|r|"|\\)/g,(_e,t)=>D[t]??t)),t.push({key:e,value:i})}return t}
// prettier-ignore
export function renderFormat(e:{key:string;value:string|null}[]):string{return e.map(({key:e,value:t})=>e?t===``||t==null?`${e}=`:/^\s|\s$/.test(t)||/\s/.test(t)||/[#"'`=\\]/.test(t)||t.includes(`
`)||t.includes(`\r`)?t.includes(`\r`)?`${e}="${t.replace(/\\/g,`\\\\`).replace(/"/g,`\\"`).replace(/\r/g,`\\r`)}"`:!t.includes(`"`)&&!t.includes(`\\`)?`${e}="${t}"`:t.includes(`'`)?t.includes("`")?`${e}="${t.replace(/\\/g,`\\\\`).replace(/"/g,`\\"`)}"`:`${e}=\`${t}\``:`${e}='${t}'`:`${e}=${t}`:``).filter(e=>e!==``).join(`
`)}
