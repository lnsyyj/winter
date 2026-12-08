/* ============ INIT ============ */
initScope();renderFleet();renderDashboard();renderResources();renderServerMgmt();renderOSDs();renderTasks();renderAudit();
loadFromAPI();
const initPage=location.hash.replace('#','')||'fleet';
if(PAGE_NAMES[initPage]) showPage(initPage);

