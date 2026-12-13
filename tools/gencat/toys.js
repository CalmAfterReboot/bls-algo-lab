/* Toy figures: one small animated SVG per algorithm, drawn by kind.
   Shared by the lab (lab/index.html) and the story page (web/index.html); gencat
   inlines this file at the __TOYS_JS__ marker. Toys are decorative (aria-hidden):
   every toy sits next to a text name, so nothing is conveyed by the picture alone.
   A toy animates only while it has the class "play" (set when on screen or
   poked); prefers-reduced-motion stops all motion. */
const TOY_CSS = `
.toy{display:block;width:100%;height:auto;overflow:visible}
.toy .bd{fill:var(--tc);stroke:var(--ink);stroke-width:2.5}
.toy .ln{fill:none;stroke:var(--ink);stroke-width:2.5;stroke-linecap:round;stroke-linejoin:round}
.toy .fx{fill:var(--bg);stroke:var(--ink);stroke-width:2}
.toy .ey{fill:var(--ink)}
.toy .hi{fill:var(--tc)}
.toy *{transform-box:fill-box;transform-origin:center}
.toy.play .drop{animation:t-drop 1.6s cubic-bezier(.5,0,.75,0) infinite}
.toy.play .drop:nth-of-type(2){animation-delay:.55s}.toy.play .drop:nth-of-type(3){animation-delay:1.1s}
.toy.play .leak{animation:t-leak 1.6s ease-in infinite}
.toy.play .spin{animation:t-spin 5s linear infinite;transform-origin:50% 50%}
.toy.play .needle{animation:t-needle 2.4s ease-in-out infinite;transform-origin:50% 100%}
.toy.play .pop{animation:t-pop 2.4s ease-in-out infinite}
.toy.play .pop:nth-of-type(2n){animation-delay:.4s}.toy.play .pop:nth-of-type(3n){animation-delay:.8s}
.toy.play .shackle{animation:t-shackle 2.4s ease-in-out infinite}
.toy.play .bit{animation:t-bit 1.8s steps(1) infinite}
.toy.play .bit:nth-of-type(3n){animation-delay:.6s}.toy.play .bit:nth-of-type(3n+1){animation-delay:1.2s}
.toy.play .stack{animation:t-stack 2.4s ease-out infinite}
.toy.play .stack:nth-of-type(2){animation-delay:.3s}.toy.play .stack:nth-of-type(3){animation-delay:.6s}
.toy.play .squeeze{animation:t-squeeze 1.8s ease-in-out infinite;transform-origin:50% 100%}
.toy.play .belt{animation:t-belt 1.2s linear infinite}
.toy.play .hand{animation:t-spin 3s linear infinite;transform-origin:50% 100%}
.toy.play .blink{animation:t-blink 4s infinite}
@keyframes t-drop{0%{transform:translateY(-14px);opacity:0}20%{opacity:1}100%{transform:translateY(26px);opacity:0}}
@keyframes t-leak{0%,40%{transform:translateY(0);opacity:0}50%{opacity:1}100%{transform:translateY(16px);opacity:0}}
@keyframes t-spin{to{transform:rotate(360deg)}}
@keyframes t-needle{0%,100%{transform:rotate(-50deg)}50%{transform:rotate(50deg)}}
@keyframes t-pop{0%,100%{transform:scale(1)}50%{transform:scale(1.25)}}
@keyframes t-shackle{0%,60%,100%{transform:translateY(0)}75%{transform:translateY(-7px)}}
@keyframes t-bit{0%{fill:var(--bg)}50%{fill:var(--tc)}}
@keyframes t-stack{0%{transform:translateY(-18px);opacity:0}40%,100%{transform:translateY(0);opacity:1}}
@keyframes t-squeeze{0%,100%{transform:scaleY(1)}50%{transform:scaleY(.62)}}
@keyframes t-belt{to{transform:translateX(-16px)}}
@keyframes t-blink{0%,92%,100%{transform:scaleY(1)}96%{transform:scaleY(.1)}}
@media (prefers-reduced-motion:reduce){.toy *{animation:none!important}}`;
/* eyes give every toy the same friendly face; the body differs per kind */
const toyEyes = (x, y) => `<g class="blink"><circle class="ey" cx="${x - 7}" cy="${y}" r="2.6"/><circle class="ey" cx="${x + 7}" cy="${y}" r="2.6"/></g>`;
const TOY_KINDS = {
 bucket: () => `<circle class="hi drop" cx="50" cy="16" r="5"/><circle class="hi drop" cx="42" cy="16" r="5"/><circle class="hi drop" cx="58" cy="16" r="5"/>
  <path class="bd" d="M24 38h52l-6 44a6 6 0 0 1-6 5H36a6 6 0 0 1-6-5z"/>${toyEyes(50, 58)}<path class="ln" d="M44 68q6 5 12 0"/><circle class="hi leak" cx="50" cy="92" r="3.5"/>`,
 dial: () => `<rect class="bd" x="18" y="30" width="64" height="56" rx="16"/><path class="fx" d="M30 70a20 20 0 0 1 40 0z"/>
  <line class="ln needle" x1="50" y1="70" x2="50" y2="52"/>${toyEyes(50, 44)}<circle class="ey" cx="50" cy="70" r="3"/>`,
 tree: () => `<path class="ln" d="M50 30L30 58M50 30l20 28M30 58l-10 22M30 58l10 22M70 58l-10 22M70 58l10 22"/>
  <circle class="bd pop" cx="50" cy="28" r="12"/>${toyEyes(50, 27)}<circle class="bd pop" cx="30" cy="58" r="7"/><circle class="bd pop" cx="70" cy="58" r="7"/>
  <circle class="fx pop" cx="20" cy="82" r="5"/><circle class="fx pop" cx="40" cy="82" r="5"/><circle class="fx pop" cx="60" cy="82" r="5"/><circle class="fx pop" cx="80" cy="82" r="5"/>`,
 ring: () => `<circle class="bd" cx="50" cy="56" r="30"/><circle class="fx" cx="50" cy="56" r="16"/>${toyEyes(50, 55)}
  <g class="spin"><circle class="fx" cx="50" cy="26" r="5"/><circle class="fx" cx="80" cy="56" r="5"/><circle class="fx" cx="50" cy="86" r="5"/><circle class="fx" cx="20" cy="56" r="5"/></g>`,
 graph: () => `<path class="ln" d="M28 36L50 60 76 34M50 60l-20 24M50 60l24 22M28 36l48-2"/>
  <circle class="bd" cx="50" cy="60" r="13"/>${toyEyes(50, 59)}<circle class="fx pop" cx="28" cy="36" r="6"/><circle class="fx pop" cx="76" cy="34" r="6"/><circle class="fx pop" cx="30" cy="84" r="6"/><circle class="fx pop" cx="74" cy="82" r="6"/>`,
 lock: () => `<path class="ln shackle" d="M36 44V34a14 14 0 0 1 28 0v10"/><rect class="bd" x="24" y="44" width="52" height="42" rx="10"/>${toyEyes(50, 60)}<path class="ln" d="M50 70v8"/>`,
 sieve: () => `<path class="bd" d="M16 34h68l-10 44H26z"/>${toyEyes(50, 46)}
  <rect class="fx bit" x="28" y="58" width="8" height="8" rx="2"/><rect class="fx bit" x="40" y="58" width="8" height="8" rx="2"/><rect class="fx bit" x="52" y="58" width="8" height="8" rx="2"/><rect class="fx bit" x="64" y="58" width="8" height="8" rx="2"/>
  <circle class="hi drop" cx="50" cy="16" r="4"/><circle class="hi drop" cx="38" cy="16" r="4"/><circle class="hi drop" cx="62" cy="16" r="4"/>`,
 blocks: () => `<rect class="bd" x="22" y="64" width="56" height="22" rx="5"/>${toyEyes(50, 75)}<rect class="fx stack" x="30" y="44" width="40" height="18" rx="4"/><rect class="fx stack" x="36" y="26" width="28" height="16" rx="4"/><rect class="hi stack" x="42" y="12" width="16" height="12" rx="3"/>`,
 press: () => `<rect class="ln" x="18" y="16" width="64" height="8" rx="3"/><line class="ln" x1="50" y1="24" x2="50" y2="34"/>
  <g class="squeeze"><rect class="bd" x="26" y="36" width="48" height="50" rx="12"/>${toyEyes(50, 56)}<path class="ln" d="M44 68q6 4 12 0"/></g>`,
 conveyor: () => `<rect class="bd" x="14" y="62" width="72" height="20" rx="10"/><circle class="fx" cx="24" cy="72" r="5"/><circle class="fx" cx="76" cy="72" r="5"/>
  <svg x="14" y="34" width="72" height="28" overflow="hidden"><g class="belt"><rect class="hi" x="2" y="8" width="12" height="12" rx="3"/><rect class="fx" x="18" y="8" width="12" height="12" rx="3"/><rect class="hi" x="34" y="8" width="12" height="12" rx="3"/><rect class="fx" x="50" y="8" width="12" height="12" rx="3"/><rect class="hi" x="66" y="8" width="12" height="12" rx="3"/><rect class="fx" x="82" y="8" width="12" height="12" rx="3"/></g></svg>${toyEyes(50, 72)}`,
 clock: () => `<circle class="bd" cx="50" cy="56" r="30"/><circle class="fx" cx="50" cy="56" r="20"/><line class="ln hand" x1="50" y1="56" x2="50" y2="40"/><circle class="ey" cx="50" cy="56" r="3"/>
  <path class="ln" d="M30 28l-6-6M70 28l6-6"/>${toyEyes(50, 82).replace('blink', 'blink" opacity="0')}`
};
function toySVG(kind, color, label){
 const body = (TOY_KINDS[kind] || TOY_KINDS.blocks)();
 return `<svg class="toy" viewBox="0 0 100 100" style="--tc:${color}" aria-hidden="true" focusable="false"${label ? ` data-label="${label}"` : ''}>${body}</svg>`;
}
/* play toys only while they are on screen; saves battery on phones */
function wireToys(root){
 if (!document.getElementById('toy-css')){ const s = document.createElement('style'); s.id = 'toy-css'; s.textContent = TOY_CSS; document.head.append(s); }
 const io = 'IntersectionObserver' in window ? new IntersectionObserver(es => es.forEach(e => e.target.classList.toggle('play', e.isIntersecting)), {rootMargin: '0px 0px -10% 0px'}) : null;
 (root || document).querySelectorAll('svg.toy').forEach(t => io ? io.observe(t) : t.classList.add('play'));
}
