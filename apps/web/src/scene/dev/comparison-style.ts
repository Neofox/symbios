// Loaded exclusively by the private recording viewer. It lays its dense cards out as a grid over
// the scene; the colours, the type and the blocks come from ui.css.
export const comparisonStyle = `
.hud.recording{--a:#146758;--b:#a44122;font-size:14px;font-variant-numeric:tabular-nums;
  display:grid;grid-template-columns:290px 1fr;grid-template-rows:auto minmax(0,1fr);align-items:start;gap:14px;padding:16px 16px 84px}
.hud.recording .left{display:contents}
.hud.recording :is(button,select,input){font-size:14px;min-height:30px;padding:0 9px}
.hud.recording select{text-transform:capitalize;padding:0 5px}
.hud.recording button[aria-pressed=true],.hud.recording .dock>button:first-of-type{color:#fff;background:var(--a)}
.hud.recording .world,.hud.recording .lab-map{position:static;width:100%;grid-column:1}
.hud.recording .lab-map{grid-row:1;display:grid;grid-template-columns:1fr auto;align-items:center;gap:7px;padding:10px}
.hud.recording .lab-map>:not(select:nth-child(2),input),.hud.recording .lab-map:has(input[hidden]) select{grid-column:1/-1}
.hud.recording .lab-map input{width:70px}
.hud.recording .lab-legend,.hud.recording .lab-scale{display:flex;align-items:center;gap:5px;width:100%;color:var(--soft)}
.hud.recording .lab-legend i{width:10px;height:10px;margin-left:6px}
.hud.recording .lab-legend i:first-child{margin-left:0}
.hud.recording .lab-scale i{flex:1;height:8px}
.hud.recording .lab-note{color:var(--soft);overflow-wrap:anywhere}
.hud.recording .lab-note.warn{color:var(--warn)}
.hud.recording .world{grid-row:2;max-height:100%}
.hud.recording .dock{position:absolute;left:16px;bottom:21px;width:auto;max-width:calc(100vw - 470px)}
.hud.recording .tools{position:absolute;left:16px;bottom:90px;width:290px;max-height:calc(100% - 110px);z-index:1}
.hud.recording .comparison{position:absolute;right:16px;top:16px;width:414px;max-width:calc(100vw - 32px);max-height:calc(100% - 37px)}
.hud.recording .comparison summary{font-size:19px;color:var(--ink)}
.hud.recording .comparison summary output{float:right;font-size:14px;line-height:1.9;font-variant-numeric:tabular-nums}
.hud.recording .lab-heading,.hud.recording .lab-groups,.hud.recording .lab-subject{display:flex;align-items:center;gap:5px;margin:9px 0}
.hud.recording .lab-heading button{flex:1;min-width:0;display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;text-transform:capitalize;color:var(--a)}
.hud.recording .lab-heading [data-side=B]{color:var(--b)}
.hud.recording .lab-heading button[aria-pressed=true]{color:#fff}
.hud.recording .lab-heading [data-side=B][aria-pressed=true]{background:var(--b)}
.hud.recording .lab-groups{gap:0;border-bottom:2px solid var(--well)}
.hud.recording .lab-groups button{padding:5px 3px;flex:1;border-bottom:3px solid transparent;background:none;color:var(--soft);border-radius:0}
.hud.recording .lab-groups button[aria-pressed=true]{color:var(--a);border-color:var(--a);background:none}
.hud.recording .lab-subject select{flex:1;min-width:0}
.hud.recording .lab-subject span{color:var(--soft)}
.hud.recording .lab-plot-heading{display:flex;align-items:baseline;justify-content:space-between;gap:8px}
.hud.recording .lab-plot-heading strong{white-space:nowrap}
.hud.recording .lab-chart{margin:8px 0;color:var(--soft)}
.hud.recording .lab-chart svg{width:100%;height:84px;display:block;cursor:crosshair;background:var(--well)}
.hud.recording .line-A{stroke:var(--a)}.hud.recording .line-B{stroke:var(--b);stroke-dasharray:5 3}
.hud.recording .dot-A{fill:var(--a)}.hud.recording .dot-B{fill:var(--b)}
.hud.recording .lab-axis{display:flex;justify-content:space-between;gap:6px;margin-top:3px}
.hud.recording .lab-timeline{display:block;width:100%;min-height:15px;accent-color:var(--a);margin:3px 0 8px;padding:0;background:none;cursor:ew-resize}
.hud.recording .lab-events{display:flex;align-items:center;gap:5px;flex-wrap:wrap}
.hud.recording .lab-events::before{content:"Jump";color:var(--soft)}
.hud.recording .lab-events button{min-height:26px;padding:3px 8px;text-transform:capitalize}
.hud.recording .comparison th{font-weight:600;color:var(--soft)}
.hud.recording .comparison :is(th,td){padding:3px 1px;line-height:1.25;overflow-wrap:anywhere}
.hud.recording .comparison td:first-child{width:27%}
.hud.recording .comparison :is(td,th):nth-child(2){color:var(--a)}
.hud.recording .comparison :is(td,th):nth-child(3){color:var(--b)}
.hud.recording .comparison td[data-value=delta]{font-weight:650}
.hud.recording .comparison td small{font-size:12px;font-weight:400}
.hud.recording .comparison td button{justify-content:start;white-space:normal;min-height:24px;font-weight:500;background:none;padding:3px 2px;text-align:left}
.hud.recording .comparison td button[aria-pressed=true]{font-weight:700;color:var(--a);background:none}
.hud.recording .comparison tr:has([aria-pressed=true]){background:var(--well)}
.hud.recording .comparison th:nth-child(2)::before,.hud.recording .comparison th:nth-child(3)::before{
  display:inline-block;width:18px;margin-right:5px;content:"";vertical-align:middle;border-top:2px solid currentColor}
.hud.recording .comparison th:nth-child(3)::before{border-style:dashed none none}
@media(max-width:1000px){
 .hud.recording .comparison{width:366px}
 .hud.recording .dock{max-width:calc(100vw - 414px)}
 .hud.recording{padding-bottom:130px}
}
@media(max-width:820px){
 .hud.recording{padding:8px 8px 130px;grid-template-columns:min(318px,100vw - 16px) 1fr}
 .hud.recording .world{max-height:24vh}
 .hud.recording:has(.lab-scale:not([hidden])) .world{max-height:19vh}
 .hud.recording .dock{left:8px;bottom:12px;max-width:calc(100vw - 16px)}
 .hud.recording .comparison{top:auto;bottom:130px;right:8px;padding:10px 12px;width:min(394px,100vw - 16px);max-width:none;max-height:calc(100% - 320px)}
 .hud.recording .comparison summary{font-size:17px}
 .hud.recording .lab-chart svg{height:56px}
 .hud.recording:has(.comparison[open]) .world{display:none}
 .hud.recording .comparison:not([open]){width:min(272px,100vw - 16px)}
}
@media(max-height:510px){
 .hud.recording .comparison{max-height:calc(100% - 126px);bottom:102px}
 .hud.recording .world{display:none}
}
`;
