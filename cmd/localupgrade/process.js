// AppKit addresses exactly the installed bundle even when other copies share its ID.
ObjC.import('AppKit')
function run([action, target, identifier]) {
    const apps = $.NSRunningApplication.runningApplicationsWithBundleIdentifier(identifier)
    const path = ObjC.unwrap($(target).stringByResolvingSymlinksInPath)
    const matches = []
    for (let i = 0; i < apps.count; i++) {
        const app = apps.objectAtIndex(i)
        if (ObjC.unwrap(app.bundleURL.path.stringByResolvingSymlinksInPath) === path) {
            matches.push(app)
        }
    }
    if (matches.length > 1) throw Error('Multiple running instances use this bundle. Quit them before updating.')
    if (matches.length === 0) return '0'
    const app = matches[0]
    if (action === 'quit' && !app.terminate) throw Error('The application declined to quit.')
    return String(app.processIdentifier)
}
