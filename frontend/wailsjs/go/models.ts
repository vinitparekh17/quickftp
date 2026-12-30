export namespace main {
	
	export class ApprovalDTO {
	    backupMode: string;
	    deleteExtra: boolean;
	    deletes: number;
	    confirmedName: string;
	    iisOfflinePage: string;
	    iisShutdownDelay: number;
	
	    static createFrom(source: any = {}) {
	        return new ApprovalDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.backupMode = source["backupMode"];
	        this.deleteExtra = source["deleteExtra"];
	        this.deletes = source["deletes"];
	        this.confirmedName = source["confirmedName"];
	        this.iisOfflinePage = source["iisOfflinePage"];
	        this.iisShutdownDelay = source["iisShutdownDelay"];
	    }
	}
	export class CommitDTO {
	    hash: string;
	    branch: string;
	    subject: string;
	    dirty: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CommitDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.branch = source["branch"];
	        this.subject = source["subject"];
	        this.dirty = source["dirty"];
	    }
	}
	export class ConnectionDTO {
	    id: number;
	    name: string;
	    host: string;
	    port: number;
	    protocol: string;
	    username: string;
	    password: string;
	    remoteRoot: string;
	    tlsVerify: boolean;
	    createdAt: string;
	    environment: string;
	    lastCheckAt: string;
	    lastCheckError: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.protocol = source["protocol"];
	        this.username = source["username"];
	        this.password = source["password"];
	        this.remoteRoot = source["remoteRoot"];
	        this.tlsVerify = source["tlsVerify"];
	        this.createdAt = source["createdAt"];
	        this.environment = source["environment"];
	        this.lastCheckAt = source["lastCheckAt"];
	        this.lastCheckError = source["lastCheckError"];
	    }
	}
	export class ReviewedDTO {
	    new: number;
	    replaced: number;
	    deleted: number;
	    kept: number;
	
	    static createFrom(source: any = {}) {
	        return new ReviewedDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.new = source["new"];
	        this.replaced = source["replaced"];
	        this.deleted = source["deleted"];
	        this.kept = source["kept"];
	    }
	}
	export class DeploymentDTO {
	    id: number;
	    projectId: number;
	    projectName: string;
	    projectType: string;
	    connectionId: number;
	    connectionName: string;
	    connectionHost: string;
	    connectionPort: number;
	    remoteRoot: string;
	    buildCommand: string;
	    outputRelPath: string;
	    status: string;
	    currentPhase: string;
	    backupDir: string;
	    errorMessage: string;
	    startedAt: string;
	    finishedAt: string;
	    cancelled: boolean;
	    targetRecorded: boolean;
	    backupMode: string;
	    deleteExtra: boolean;
	    reviewed?: ReviewedDTO;
	    commit: CommitDTO;
	    exceptions: string;
	    changedServer: boolean;
	    canRollBack: boolean;
	    rollbackBlocked: string;
	    rollbackStatus: string;
	    rollbackError: string;
	
	    static createFrom(source: any = {}) {
	        return new DeploymentDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.projectName = source["projectName"];
	        this.projectType = source["projectType"];
	        this.connectionId = source["connectionId"];
	        this.connectionName = source["connectionName"];
	        this.connectionHost = source["connectionHost"];
	        this.connectionPort = source["connectionPort"];
	        this.remoteRoot = source["remoteRoot"];
	        this.buildCommand = source["buildCommand"];
	        this.outputRelPath = source["outputRelPath"];
	        this.status = source["status"];
	        this.currentPhase = source["currentPhase"];
	        this.backupDir = source["backupDir"];
	        this.errorMessage = source["errorMessage"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	        this.cancelled = source["cancelled"];
	        this.targetRecorded = source["targetRecorded"];
	        this.backupMode = source["backupMode"];
	        this.deleteExtra = source["deleteExtra"];
	        this.reviewed = this.convertValues(source["reviewed"], ReviewedDTO);
	        this.commit = this.convertValues(source["commit"], CommitDTO);
	        this.exceptions = source["exceptions"];
	        this.changedServer = source["changedServer"];
	        this.canRollBack = source["canRollBack"];
	        this.rollbackBlocked = source["rollbackBlocked"];
	        this.rollbackStatus = source["rollbackStatus"];
	        this.rollbackError = source["rollbackError"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DeploymentFileDTO {
	    id: number;
	    deploymentId: number;
	    relativePath: string;
	    stage: string;
	    status: string;
	    sizeBytes: number;
	    sha256Local: string;
	    errorDetail: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new DeploymentFileDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.deploymentId = source["deploymentId"];
	        this.relativePath = source["relativePath"];
	        this.stage = source["stage"];
	        this.status = source["status"];
	        this.sizeBytes = source["sizeBytes"];
	        this.sha256Local = source["sha256Local"];
	        this.errorDetail = source["errorDetail"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class DownloadSelectionItem {
	    path: string;
	    isDir: boolean;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new DownloadSelectionItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.isDir = source["isDir"];
	        this.size = source["size"];
	    }
	}
	export class DownloadSelectionResult {
	    queued: number;
	    errors: string[];
	
	    static createFrom(source: any = {}) {
	        return new DownloadSelectionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.queued = source["queued"];
	        this.errors = source["errors"];
	    }
	}
	export class ImportResult {
	    connections: number;
	    projects: number;
	    skipped: number;
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connections = source["connections"];
	        this.projects = source["projects"];
	        this.skipped = source["skipped"];
	    }
	}
	export class ProductionRuleDTO {
	    key: string;
	    text: string;
	    reason: string;
	    recordedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ProductionRuleDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.text = source["text"];
	        this.reason = source["reason"];
	        this.recordedAt = source["recordedAt"];
	    }
	}
	export class ProjectDTO {
	    id: number;
	    name: string;
	    projectType: string;
	    localPath: string;
	    buildCommand: string;
	    outputRelPath: string;
	    artifactRulesJson: string;
	    connectionIds: number[];
	
	    static createFrom(source: any = {}) {
	        return new ProjectDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.projectType = source["projectType"];
	        this.localPath = source["localPath"];
	        this.buildCommand = source["buildCommand"];
	        this.outputRelPath = source["outputRelPath"];
	        this.artifactRulesJson = source["artifactRulesJson"];
	        this.connectionIds = source["connectionIds"];
	    }
	}
	export class RemoteDeleteItem {
	    path: string;
	    isDir: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RemoteDeleteItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.isDir = source["isDir"];
	    }
	}
	
	export class SettingsDTO {
	    backupDir: string;
	    downloadDir: string;
	    downloadConflict: string;
	    uploadConflict: string;
	    maxConcurrent: number;
	
	    static createFrom(source: any = {}) {
	        return new SettingsDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.backupDir = source["backupDir"];
	        this.downloadDir = source["downloadDir"];
	        this.downloadConflict = source["downloadConflict"];
	        this.uploadConflict = source["uploadConflict"];
	        this.maxConcurrent = source["maxConcurrent"];
	    }
	}

}

export namespace storage {
	
	export class DeploymentLog {
	    id: number;
	    stream: string;
	    line: string;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new DeploymentLog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.stream = source["stream"];
	        this.line = source["line"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DeploymentLogPage {
	    entries: DeploymentLog[];
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new DeploymentLogPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entries = this.convertValues(source["entries"], DeploymentLog);
	        this.total = source["total"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace transfer {
	
	export class ConnectionSnapshot {
	    host: string;
	    port: number;
	    protocol: string;
	    username: string;
	    tlsVerify: boolean;
	    credentialKey: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.port = source["port"];
	        this.protocol = source["protocol"];
	        this.username = source["username"];
	        this.tlsVerify = source["tlsVerify"];
	        this.credentialKey = source["credentialKey"];
	    }
	}
	export class Activity {
	    id: string;
	    deploymentId?: number;
	    batchId?: string;
	    batchName?: string;
	    direction: string;
	    connectionId: number;
	    connectionName: string;
	    remotePath: string;
	    localPath: string;
	    downloadRoot?: string;
	    status: string;
	    bytes: number;
	    total: number;
	    // Go type: time
	    startedAt: any;
	    // Go type: time
	    finishedAt?: any;
	    error?: string;
	    verification?: string;
	    conflictPolicy?: string;
	    profile: ConnectionSnapshot;
	
	    static createFrom(source: any = {}) {
	        return new Activity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.deploymentId = source["deploymentId"];
	        this.batchId = source["batchId"];
	        this.batchName = source["batchName"];
	        this.direction = source["direction"];
	        this.connectionId = source["connectionId"];
	        this.connectionName = source["connectionName"];
	        this.remotePath = source["remotePath"];
	        this.localPath = source["localPath"];
	        this.downloadRoot = source["downloadRoot"];
	        this.status = source["status"];
	        this.bytes = source["bytes"];
	        this.total = source["total"];
	        this.startedAt = this.convertValues(source["startedAt"], null);
	        this.finishedAt = this.convertValues(source["finishedAt"], null);
	        this.error = source["error"];
	        this.verification = source["verification"];
	        this.conflictPolicy = source["conflictPolicy"];
	        this.profile = this.convertValues(source["profile"], ConnectionSnapshot);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class RemoteFile {
	    path: string;
	    size: number;
	    sizeKnown: boolean;
	    isDir: boolean;
	    // Go type: time
	    modified?: any;
	
	    static createFrom(source: any = {}) {
	        return new RemoteFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.size = source["size"];
	        this.sizeKnown = source["sizeKnown"];
	        this.isDir = source["isDir"];
	        this.modified = this.convertValues(source["modified"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

