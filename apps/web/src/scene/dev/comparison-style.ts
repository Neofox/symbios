// Loaded exclusively by the private recording viewer.
export const comparisonStyle = `
.hud.recording{--ink:#263b32;--soft:#606654;--a:#146758;--b:#a44122;--line:#ddd9c6;--sheet:#fffcf1f7;
  --font:system-ui,-apple-system,sans-serif;color:var(--ink);font:12px/1.4 var(--font);font-variant-numeric:tabular-nums;
  display:grid;grid-template-columns:276px 1fr;grid-template-rows:auto minmax(0,1fr);align-items:start;gap:10px;padding:16px 16px 84px}
.hud.recording.hidden{display:none}
.hud.recording [hidden]{display:none!important}
.hud.recording .card{box-sizing:border-box;background:var(--sheet);color:var(--ink);border:1px solid #d3cfbd;
  border-radius:12px;box-shadow:0 3px 14px #25291424,0 1px 2px #25291416}
.hud.recording .card::before,.hud.recording .card::after{display:none}
.hud.recording button,.hud.recording select,.hud.recording input{font:600 12px/1.3 var(--font);box-sizing:border-box;min-height:29px;
  background:#fffdf7;color:var(--ink);border:1px solid #d4d3c3;border-radius:6px;box-shadow:none;text-shadow:none;max-width:100%}
.hud.recording select{font-weight:500;text-transform:capitalize;padding:4px 5px}
.hud.recording :is(button,select,input):focus-visible{outline:2px solid var(--a);outline-offset:2px}
.hud.recording button:not(:disabled):hover{background:#e4ece1;color:var(--a)}
.hud.recording button[aria-pressed=true],.hud.recording .bl>button:first-of-type{color:#fff;background:var(--a);border-color:var(--a)}
.hud.recording .tl,.hud.recording .lab-map{position:static;width:100%;grid-column:1}
.hud.recording .lab-map{grid-row:1;display:grid;grid-template-columns:1fr auto;align-items:center;gap:7px;padding:10px}
.hud.recording .lab-map>:not(select:nth-child(2),input),.hud.recording .lab-map:has(input[hidden]) select{grid-column:1/-1}
.hud.recording .lab-map input{width:62px}
.hud.recording .lab-legend,.hud.recording .lab-scale{display:flex;align-items:center;gap:5px;width:100%;font-size:11px;color:var(--soft)}
.hud.recording .lab-legend i{border-radius:2px;width:10px;height:10px;margin-left:6px}
.hud.recording .lab-legend i:first-child{margin-left:0}
.hud.recording .lab-scale i{border-radius:4px;flex:1;height:8px}
.hud.recording .lab-note{font-size:11px;color:var(--soft);overflow-wrap:anywhere}
.hud.recording .lab-note.warn{color:#962b1b}
.hud.recording .tl{grid-row:2;max-height:100%}
.hud.recording .tl h1{color:var(--ink)}
.hud.recording .bl{left:16px;bottom:16px;max-width:calc(100vw - 450px)}
.hud.recording .br{bottom:90px;left:16px;width:276px}
.hud.recording .comparison{right:16px;top:16px;width:394px;max-width:calc(100vw - 32px);
  max-height:calc(100% - 32px);overflow:auto;padding:14px 16px;scrollbar-width:thin}
.hud.recording .comparison summary{font:600 19px/1.3 Georgia,serif;cursor:pointer}
.hud.recording .comparison summary output{float:right;font:600 13px/1.9 var(--font);font-variant-numeric:tabular-nums}
.hud.recording .lab-heading,.hud.recording .lab-groups,.hud.recording .lab-subject{display:flex;align-items:center;gap:5px;margin:9px 0}
.hud.recording .lab-heading button{flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;text-transform:capitalize;
  border-color:#bfd3c8;color:var(--a)}
.hud.recording .lab-heading [data-side=B]{color:var(--b);border-color:#e6bca8}
.hud.recording .lab-heading button[aria-pressed=true]{background:var(--a);color:white}
.hud.recording .lab-heading [data-side=B][aria-pressed=true]{background:var(--b);color:white;border-color:var(--b)}
.hud.recording .lab-groups{gap:0;border-bottom:1px solid var(--line)}
.hud.recording .lab-groups button{padding:5px 3px;flex:1;border:0;border-bottom:2px solid transparent;background:none;color:var(--soft);border-radius:0}
.hud.recording .lab-groups button[aria-pressed=true]{color:var(--a);border-color:var(--a)}
.hud.recording .lab-subject select{flex:1;min-width:0}
.hud.recording .lab-subject span{font:12px ui-monospace,monospace;color:var(--soft)}
.hud.recording .lab-plot-heading{display:flex;align-items:baseline;justify-content:space-between;gap:8px}
.hud.recording .lab-plot-heading strong{white-space:nowrap}
.hud.recording .lab-chart{margin:8px 0;color:var(--soft);font-size:11px}
.hud.recording .lab-chart svg{width:100%;height:84px;display:block;cursor:crosshair;background:#f5f4e8;border-radius:6px}
.hud.recording .line-A{stroke:var(--a)}.hud.recording .line-B{stroke:var(--b);stroke-dasharray:5 3}
.hud.recording .dot-A{fill:var(--a)}.hud.recording .dot-B{fill:var(--b)}
.hud.recording .lab-axis{display:flex;justify-content:space-between;gap:6px;margin-top:3px}
.hud.recording .lab-timeline{display:block;width:100%;min-height:15px;accent-color:var(--a);margin:3px 0 8px;padding:0;cursor:ew-resize}
.hud.recording .lab-events{display:flex;align-items:center;gap:5px;flex-wrap:wrap}
.hud.recording .lab-events::before{content:"Jump";color:var(--soft);font-size:11px}
.hud.recording .lab-events button{font-size:11px;font-weight:550;min-height:23px;padding:3px 7px;text-transform:capitalize}
.hud.recording .comparison th{font-weight:600;color:var(--soft)}
.hud.recording .comparison :is(th,td){border-color:var(--line);padding:3px 1px;line-height:1.25;overflow-wrap:anywhere}
.hud.recording .comparison td:first-child{width:27%}
.hud.recording .comparison :is(td,th):nth-child(2){color:var(--a)}
.hud.recording .comparison :is(td,th):nth-child(3){color:var(--b)}
.hud.recording .comparison td[data-value=delta]{font-weight:650}
.hud.recording .comparison td small{font-size:10px;font-weight:400}
.hud.recording .comparison td button{min-height:21px;font-size:11.5px;font-weight:500;background:none;border:0;padding:3px 2px;text-align:left}
.hud.recording .comparison td button[aria-pressed=true]{font-weight:700;color:var(--a)}
.hud.recording .comparison tr:has([aria-pressed=true]){background:#deeadf}
.hud.recording .comparison th:nth-child(2)::before,.hud.recording .comparison th:nth-child(3)::before{
  display:inline-block;width:18px;margin-right:5px;content:"";vertical-align:middle;border-top:2px solid currentColor}
.hud.recording .comparison th:nth-child(3)::before{border-style:dashed none none}
@media(max-width:1000px){
 .hud.recording .comparison{width:358px}
 .hud.recording .bl{max-width:calc(100vw - 406px)}
 .hud.recording{padding-bottom:120px}
}
@media(max-width:820px){
 .hud.recording{padding:8px 8px 120px;grid-template-columns:min(318px,100vw - 16px) 1fr}
 .hud.recording .tl{max-height:24vh}
 .hud.recording:has(.lab-scale:not([hidden])) .tl{max-height:19vh}
 .hud.recording .bl{left:8px;bottom:8px;max-width:calc(100vw - 16px)}
 .hud.recording .comparison{top:auto;bottom:115px;right:8px;padding:10px 12px;width:min(394px,100vw - 16px);max-width:none;max-height:calc(100% - 305px)}
 .hud.recording .comparison summary{font-size:16px}
 .hud.recording .comparison summary output{line-height:1.6}
 .hud.recording .lab-chart svg{height:56px}
 .hud.recording:has(.comparison[open]) .tl{display:none}
 .hud.recording .comparison:not([open]){width:min(272px,100vw - 16px)}
 .hud.recording .comparison td{font-size:11px}
}
@media(max-height:510px){
 .hud.recording .comparison{max-height:calc(100% - 126px);bottom:102px}
 .hud.recording .tl{display:none}
}
`;
