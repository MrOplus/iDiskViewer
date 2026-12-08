export namespace main {
	
	export class TrashResult {
	    failed: Record<string, string>;
	    freedBytes: number;
	    freedFiles: number;
	    root?: tree.NodeDTO;
	
	    static createFrom(source: any = {}) {
	        return new TrashResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.failed = source["failed"];
	        this.freedBytes = source["freedBytes"];
	        this.freedFiles = source["freedFiles"];
	        this.root = this.convertValues(source["root"], tree.NodeDTO);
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

export namespace tree {
	
	export class NodeDTO {
	    id: number;
	    name: string;
	    path: string;
	    size: number;
	    isDir: boolean;
	    modTime: number;
	    childCount: number;
	    percent: number;
	
	    static createFrom(source: any = {}) {
	        return new NodeDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.size = source["size"];
	        this.isDir = source["isDir"];
	        this.modTime = source["modTime"];
	        this.childCount = source["childCount"];
	        this.percent = source["percent"];
	    }
	}
	export class TreeNode {
	    id: number;
	    name: string;
	    path: string;
	    size: number;
	    isDir: boolean;
	    modTime: number;
	    childCount: number;
	    percent: number;
	    children?: TreeNode[];
	
	    static createFrom(source: any = {}) {
	        return new TreeNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.size = source["size"];
	        this.isDir = source["isDir"];
	        this.modTime = source["modTime"];
	        this.childCount = source["childCount"];
	        this.percent = source["percent"];
	        this.children = this.convertValues(source["children"], TreeNode);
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

export namespace volumes {
	
	export class Volume {
	    name: string;
	    mountpoint: string;
	    fsType: string;
	    total: number;
	    free: number;
	    used: number;
	    usedPercent: number;
	    removable: boolean;
	    network: boolean;
	    isRoot: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Volume(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.mountpoint = source["mountpoint"];
	        this.fsType = source["fsType"];
	        this.total = source["total"];
	        this.free = source["free"];
	        this.used = source["used"];
	        this.usedPercent = source["usedPercent"];
	        this.removable = source["removable"];
	        this.network = source["network"];
	        this.isRoot = source["isRoot"];
	    }
	}

}

